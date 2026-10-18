package auth

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
)

func TestSetupLoginAndPasswordChange(t *testing.T) {
	database := testkit.Database(t)
	cfg := config.Config{BetterAuthSecret: strings.Repeat("s", 32), SetupTokenFile: filepath.Join(t.TempDir(), "token"), Origin: "https://panel.test"}
	s := New(repo.NewAuth(database), repo.NewActivity(database), cfg)
	ctx := context.Background()
	path, err := s.EnsureSetupToken(ctx)
	if err != nil {
		t.Fatal(err)
	}
	token, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateFirstAdmin(ctx, "invalid", "admin@example.test", "secure-password", "Admin", "setup-test"); err != ErrInvalidSetupToken {
		t.Fatal(err)
	}
	id, err := s.CreateFirstAdmin(ctx, strings.TrimSpace(string(token)), "admin@example.test", "secure-password", "Admin", "setup-test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateFirstAdmin(ctx, string(token), "other@example.test", "secure-password", "Other", "setup-test"); err != ErrSetupComplete {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "https://panel.test/api/auth/login", nil)
	w := httptest.NewRecorder()
	session, err := s.Login(ctx, w, r, "ADMIN@example.test", "secure-password")
	if err != nil || session.User.ID != id {
		t.Fatal(session, err)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].Name != SecureSessionCookieName {
		t.Fatal(cookies)
	}
	r.AddCookie(cookies[0])
	if _, err := s.GetSession(ctx, r); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangePassword(ctx, id, "secure-password", "replacement-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSession(ctx, r); err == nil {
		t.Fatal("old session still valid")
	}
	if _, err := s.Login(ctx, httptest.NewRecorder(), r, "admin@example.test", "secure-password"); err != ErrInvalidCredentials {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, httptest.NewRecorder(), r, "admin@example.test", "replacement-password"); err != nil {
		t.Fatal(err)
	}
}
