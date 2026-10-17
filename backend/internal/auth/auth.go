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

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"golang.org/x/crypto/scrypt"
	"golang.org/x/text/unicode/norm"
)

const SessionCookieName = "dokku-panel.session_token"
const SecureSessionCookieName = "__Secure-dokku-panel.session_token"
const sessionLifetime = 12 * time.Hour

var ErrInvalidCredentials = errors.New("invalid email or password")
var ErrSetupComplete = errors.New("setup has already been completed")
var ErrInvalidSetupToken = errors.New("invalid setup token")

type Service struct {
	DB      *sql.DB
	Config  config.Config
	setupMu sync.Mutex
}
type User struct{ ID, Name, Email, Role string }
type Session struct {
	ID, Token string
	ExpiresAt time.Time
	User      User
}

func New(db *sql.DB, cfg config.Config) *Service { return &Service{DB: db, Config: cfg} }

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
	security.AuditSecurity(ctx, s.DB, security.AuditInput{Event: "setup.token.created", Result: "success"})
	return path, nil
}

func (s *Service) HasUsers(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM "user"`).Scan(&n)
	return n > 0, err
}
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
	status := security.SetupLimiter.Check(ip)
	if !status.Allowed {
		security.AuditSecurity(ctx, s.DB, security.AuditInput{Event: "setup.blocked", IP: ip, Result: "error", Message: "Rate limited"})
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
		security.SetupLimiter.RecordFailure(ip)
		security.AuditSecurity(ctx, s.DB, security.AuditInput{Event: "setup.token.invalid", IP: ip, Result: "error"})
		return "", ErrInvalidSetupToken
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	now := time.Now().UnixMilli()
	userID := security.NewID()
	acctID := security.NewID()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO "user" (id,name,email,email_verified,created_at,updated_at,role) VALUES (?,?,?,?,?,?,?)`, userID, name, email, 1, now, now, "admin"); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO account (id, account_id, provider_id, user_id, password, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`, acctID, userID, "credential", userID, hash, now, now); err != nil {
		return "", err
	}
	_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO settings (key,value,updated_by,updated_at) VALUES ('setup.complete','true',?,?)`, userID, now)
	if err = tx.Commit(); err != nil {
		return "", err
	}
	_ = os.Remove(s.Config.SetupTokenFile)
	security.SetupLimiter.Reset(ip)
	security.AuditSecurity(ctx, s.DB, security.AuditInput{Event: "setup.completed", Actor: &security.Actor{ID: userID, Email: email}, IP: ip, Result: "success"})
	return userID, nil
}

func (s *Service) Login(ctx context.Context, w http.ResponseWriter, r *http.Request, email, password string) (*Session, error) {
	ip := ClientIP(r)
	normalized := strings.ToLower(strings.TrimSpace(email))
	ipKey := "ip:" + ip
	acctKey := "acct:" + normalized
	ipStatus, acctStatus := security.LoginIPLimiter.Check(ipKey), security.LoginAccountLimiter.Check(acctKey)
	if !ipStatus.Allowed || !acctStatus.Allowed {
		security.AuditSecurity(ctx, s.DB, security.AuditInput{Event: "auth.login.blocked", IP: ip, Result: "error"})
		return nil, fmt.Errorf("rate limited")
	}
	var u User
	var hash string
	err := s.DB.QueryRowContext(ctx, `SELECT u.id, u.name, u.email, u.role, a.password FROM "user" u JOIN account a ON a.user_id=u.id WHERE lower(u.email)=? AND a.provider_id='credential' LIMIT 1`, normalized).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &hash)
	if err != nil || !VerifyPassword(hash, password) {
		security.LoginIPLimiter.RecordFailure(ipKey)
		security.LoginAccountLimiter.RecordFailure(acctKey)
		security.AuditSecurity(ctx, s.DB, security.AuditInput{Event: "auth.login.failure", Actor: &security.Actor{Email: normalized}, IP: ip, Result: "error"})
		return nil, ErrInvalidCredentials
	}
	security.LoginIPLimiter.Reset(ipKey)
	security.LoginAccountLimiter.Reset(acctKey)
	sess, err := s.createSession(ctx, u, r)
	if err != nil {
		return nil, err
	}
	s.setCookie(w, sess.Token, sess.ExpiresAt)
	security.AuditSecurity(ctx, s.DB, security.AuditInput{Event: "auth.login.success", Actor: &security.Actor{Email: normalized}, IP: ip, Result: "success"})
	return sess, nil
}

func (s *Service) Logout(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if token := sessionToken(r); token != "" {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM session WHERE token=?`, token)
	}
	s.clearCookie(w)
	security.AuditSecurity(ctx, s.DB, security.AuditInput{Event: "auth.logout", IP: ClientIP(r), Result: "success"})
}
func (s *Service) GetSession(ctx context.Context, r *http.Request) (*Session, error) {
	token := sessionToken(r)
	if token == "" {
		return nil, sql.ErrNoRows
	}
	var sess Session
	var exp int64
	err := s.DB.QueryRowContext(ctx, `SELECT s.id,s.token,s.expires_at,u.id,u.name,u.email,u.role FROM session s JOIN "user" u ON u.id=s.user_id WHERE s.token=?`, token).Scan(&sess.ID, &sess.Token, &exp, &sess.User.ID, &sess.User.Name, &sess.User.Email, &sess.User.Role)
	if err != nil {
		return nil, err
	}
	sess.ExpiresAt = time.UnixMilli(exp)
	if time.Now().After(sess.ExpiresAt) {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM session WHERE token=?`, token)
		return nil, sql.ErrNoRows
	}
	return &sess, nil
}
func (s *Service) ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	var hash string
	err := s.DB.QueryRowContext(ctx, `SELECT password FROM account WHERE user_id=? AND provider_id='credential'`, userID).Scan(&hash)
	if err != nil || !VerifyPassword(hash, oldPassword) {
		return ErrInvalidCredentials
	}
	newHash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE account SET password=?, updated_at=? WHERE user_id=? AND provider_id='credential'`, newHash, time.Now().UnixMilli(), userID)
	if err == nil {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM session WHERE user_id=?`, userID)
	}
	return err
}

func (s *Service) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.GetSession(r.Context(), r)
		if err != nil || sess.User.Role != "admin" {
			security.AuditSecurity(r.Context(), s.DB, security.AuditInput{Event: "auth.unauthenticated", IP: ClientIP(r), Result: "error"})
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) createSession(ctx context.Context, u User, r *http.Request) (*Session, error) {
	tok := make([]byte, 32)
	if _, err := rand.Read(tok); err != nil {
		return nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(tok)
	now := time.Now()
	sess := &Session{ID: security.NewID(), Token: token, ExpiresAt: now.Add(sessionLifetime), User: u}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO session (id,expires_at,token,created_at,updated_at,ip_address,user_agent,user_id) VALUES (?,?,?,?,?,?,?,?)`, sess.ID, sess.ExpiresAt.UnixMilli(), token, now.UnixMilli(), now.UnixMilli(), ClientIP(r), r.UserAgent(), u.ID)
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
