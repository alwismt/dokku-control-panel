package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/scrypt"
	"golang.org/x/text/unicode/norm"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

const SessionCookieName = "dokku-panel.session_token"
const SecureSessionCookieName = "__Secure-dokku-panel.session_token"
const sessionLifetime = 12 * time.Hour

var ErrInvalidCredentials = errors.New("invalid email or password")
var ErrSetupComplete = errors.New("setup has already been completed")
var ErrInvalidSetupToken = errors.New("invalid setup token")

type Service struct {
	repository                   *repo.Auth
	audit                        *repo.Activity
	loginIP, loginAccount, setup *security.RateLimiter
	Config                       config.Config
	setupMu                      sync.Mutex
}

func New(repository *repo.Auth, audit *repo.Activity, cfg config.Config) *Service {
	return &Service{repository: repository, audit: audit, Config: cfg, loginIP: security.NewRateLimiter(5, 15*time.Minute, 0), loginAccount: security.NewRateLimiter(10, 15*time.Minute, 0), setup: security.NewRateLimiter(5, 15*time.Minute, 30*time.Minute)}
}

func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	saltHex := hex.EncodeToString(salt)
	key, err := scrypt.Key([]byte(norm.NFKC.String(password)), []byte(saltHex), 16384, 16, 1, 64)
	if err != nil {
		return "", err
	}
	return saltHex + ":" + hex.EncodeToString(key), nil
}

func VerifyPassword(hash, password string) bool {
	parts := strings.Split(hash, ":")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	key, err := scrypt.Key([]byte(norm.NFKC.String(password)), []byte(parts[0]), 16384, 16, 1, 64)
	if err != nil {
		return false
	}
	expected := hex.EncodeToString(key)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(parts[1])) == 1
}

func (s *Service) EnsureSetupToken(ctx context.Context) (string, error) {
	has, err := s.HasUsers(ctx)
	if err != nil {
		return "", err
	}
	path := s.Config.SetupTokenFile
	if has {
		_ = os.Remove(path)
		return "", nil
	}
	if token, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(token))) >= 32 {
		_ = os.Chmod(path, 0o600)
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	_ = os.Remove(path)
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(base64.RawURLEncoding.EncodeToString(token)+"\n"), 0o600); err != nil {
		if os.IsExist(err) {
			return path, nil
		}
		return "", err
	}
	security.AuditSecurity(ctx, s.audit.SecurityAudit, security.AuditInput{Event: "setup.token.created", Result: "success"})
	return path, nil
}

func (s *Service) HasUsers(ctx context.Context) (bool, error) { return s.repository.HasUsers(ctx) }
func (s *Service) verifySetupToken(candidate string) bool {
	b, err := os.ReadFile(s.Config.SetupTokenFile)
	if err != nil {
		return false
	}
	a := sha256String(strings.TrimSpace(string(b)))
	c := sha256String(strings.TrimSpace(candidate))
	return subtle.ConstantTimeCompare([]byte(a), []byte(c)) == 1
}
func sha256String(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }

func (s *Service) CreateFirstAdmin(ctx context.Context, token, email, password, name, ip string) (string, error) {
	status := s.setup.Check(ip)
	if !status.Allowed {
		security.AuditSecurity(ctx, s.audit.SecurityAudit, security.AuditInput{Event: "setup.blocked", IP: ip, Result: "error", Message: "Rate limited"})
		return "", fmt.Errorf("rate limited")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	if name == "" || !validEmail(email) || len(password) < 12 || len(password) > 128 || len(token) > 256 {
		return "", fmt.Errorf("invalid setup input")
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	has, err := s.HasUsers(ctx)
	if err != nil {
		return "", err
	}
	if has {
		return "", ErrSetupComplete
	}
	if !s.verifySetupToken(token) {
		s.setup.RecordFailure(ip)
		security.AuditSecurity(ctx, s.audit.SecurityAudit, security.AuditInput{Event: "setup.token.invalid", IP: ip, Result: "error"})
		return "", ErrInvalidSetupToken
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	now := time.Now().UnixMilli()
	userID := security.NewID()
	acctID := security.NewID()
	if err := s.repository.CreateAdmin(ctx, userID, acctID, name, email, hash, now); err != nil {
		return "", err
	}
	_ = os.Remove(s.Config.SetupTokenFile)
	s.setup.Reset(ip)
	security.AuditSecurity(ctx, s.audit.SecurityAudit, security.AuditInput{Event: "setup.completed", Actor: &security.Actor{ID: userID, Email: email}, IP: ip, Result: "success"})
	return userID, nil
}

func (s *Service) Login(ctx context.Context, w http.ResponseWriter, r *http.Request, email, password string) (*model.Session, error) {
	ip := ClientIP(r)
	normalized := strings.ToLower(strings.TrimSpace(email))
	ipKey := "ip:" + ip
	acctKey := "acct:" + normalized
	ipStatus, acctStatus := s.loginIP.Check(ipKey), s.loginAccount.Check(acctKey)
	if !ipStatus.Allowed || !acctStatus.Allowed {
		security.AuditSecurity(ctx, s.audit.SecurityAudit, security.AuditInput{Event: "auth.login.blocked", IP: ip, Result: "error"})
		return nil, fmt.Errorf("rate limited")
	}
	u, hash, err := s.repository.Credentials(ctx, normalized)
	if err != nil || !VerifyPassword(hash, password) {
		s.loginIP.RecordFailure(ipKey)
		s.loginAccount.RecordFailure(acctKey)
		security.AuditSecurity(ctx, s.audit.SecurityAudit, security.AuditInput{Event: "auth.login.failure", Actor: &security.Actor{Email: normalized}, IP: ip, Result: "error"})
		return nil, ErrInvalidCredentials
	}
	s.loginIP.Reset(ipKey)
	s.loginAccount.Reset(acctKey)
	sess, err := s.createSession(ctx, u, r)
	if err != nil {
		return nil, err
	}
	s.setCookie(w, sess.Token, sess.ExpiresAt)
	security.AuditSecurity(ctx, s.audit.SecurityAudit, security.AuditInput{Event: "auth.login.success", Actor: &security.Actor{Email: normalized}, IP: ip, Result: "success"})
	return sess, nil
}

func (s *Service) Logout(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if token := sessionToken(r); token != "" {
		_ = s.repository.DeleteSession(ctx, token)
	}
	s.clearCookie(w)
	security.AuditSecurity(ctx, s.audit.SecurityAudit, security.AuditInput{Event: "auth.logout", IP: ClientIP(r), Result: "success"})
}
func (s *Service) GetSession(ctx context.Context, r *http.Request) (*model.Session, error) {
	token := sessionToken(r)
	if token == "" {
		return nil, sql.ErrNoRows
	}
	sess, err := s.repository.Session(ctx, token)
	if err != nil {
		return nil, err
	}
	if time.Now().After(sess.ExpiresAt) {
		_ = s.repository.DeleteSession(ctx, token)
		return nil, sql.ErrNoRows
	}
	return sess, nil
}
func (s *Service) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	hash, err := s.repository.PasswordHash(ctx, userID)
	if err != nil || !VerifyPassword(hash, oldPassword) {
		return ErrInvalidCredentials
	}
	newHash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.repository.ChangePassword(ctx, userID, newHash, time.Now().UnixMilli())
}

func (s *Service) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.GetSession(r.Context(), r)
		if err != nil || sess.User.Role != "admin" {
			security.AuditSecurity(r.Context(), s.audit.SecurityAudit, security.AuditInput{Event: "auth.unauthenticated", IP: ClientIP(r), Result: "error"})
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) createSession(ctx context.Context, u model.User, r *http.Request) (*model.Session, error) {
	tok := make([]byte, 32)
	if _, err := rand.Read(tok); err != nil {
		return nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(tok)
	now := time.Now()
	sess := &model.Session{ID: security.NewID(), Token: token, ExpiresAt: now.Add(sessionLifetime), User: u}
	err := s.repository.CreateSession(ctx, sess, now.UnixMilli(), ClientIP(r), r.UserAgent())
	return sess, err
}
func (s *Service) cookieName() string {
	if s.Config.SecureCookies() {
		return SecureSessionCookieName
	}
	return SessionCookieName
}
func (s *Service) setCookie(w http.ResponseWriter, token string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: token, Path: "/", Expires: exp, MaxAge: int(time.Until(exp).Seconds()), HttpOnly: true, Secure: s.Config.SecureCookies(), SameSite: http.SameSiteLaxMode})
}
func (s *Service) clearCookie(w http.ResponseWriter) {
	for _, name := range []string{SessionCookieName, SecureSessionCookieName} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", Expires: time.Unix(0, 0), MaxAge: -1, HttpOnly: true, Secure: s.Config.SecureCookies(), SameSite: http.SameSiteLaxMode})
	}
}
func sessionToken(r *http.Request) string {
	for _, name := range []string{SecureSessionCookieName, SessionCookieName} {
		if c, err := r.Cookie(name); err == nil {
			return c.Value
		}
	}
	return ""
}
func ClientIP(r *http.Request) string {
	if x := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); x != "" {
		return x
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
func validEmail(v string) bool {
	return strings.Contains(v, "@") && len(v) <= 254 && !strings.ContainsAny(v, " \n\r\t")
}
