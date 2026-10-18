package repo

import (
	"context"
	"database/sql"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/model"
)

type Auth struct{ db *sql.DB }

func NewAuth(db *sql.DB) *Auth { return &Auth{db: db} }

func (a *Auth) HasUsers(ctx context.Context) (bool, error) {
	var n int
	err := a.db.QueryRowContext(ctx, `SELECT count(*) FROM "user"`).Scan(&n)
	return n > 0, err
}
func (a *Auth) CreateAdmin(ctx context.Context, userID, acctID, name, email, hash string, now int64) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO "user" (id,name,email,email_verified,created_at,updated_at,role) VALUES (?,?,?,?,?,?,?)`, userID, name, email, 1, now, now, "admin"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO account (id, account_id, provider_id, user_id, password, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`, acctID, userID, "credential", userID, hash, now, now); err != nil {
		return err
	}
	_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO settings (key,value,updated_by,updated_at) VALUES ('setup.complete','true',?,?)`, userID, now)
	return tx.Commit()
}
func (a *Auth) Credentials(ctx context.Context, email string) (model.User, string, error) {
	var u model.User
	var hash string
	err := a.db.QueryRowContext(ctx, `SELECT u.id, u.name, u.email, u.role, a.password FROM "user" u JOIN account a ON a.user_id=u.id WHERE lower(u.email)=? AND a.provider_id='credential' LIMIT 1`, email).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &hash)
	return u, hash, err
}
func (a *Auth) DeleteSession(ctx context.Context, token string) error {
	_, err := a.db.ExecContext(ctx, `DELETE FROM session WHERE token=?`, token)
	return err
}
func (a *Auth) Session(ctx context.Context, token string) (*model.Session, error) {
	var s model.Session
	var exp int64
	err := a.db.QueryRowContext(ctx, `SELECT s.id,s.token,s.expires_at,u.id,u.name,u.email,u.role FROM session s JOIN "user" u ON u.id=s.user_id WHERE s.token=?`, token).Scan(&s.ID, &s.Token, &exp, &s.User.ID, &s.User.Name, &s.User.Email, &s.User.Role)
	s.ExpiresAt = time.UnixMilli(exp)
	return &s, err
}
func (a *Auth) PasswordHash(ctx context.Context, userID string) (string, error) {
	var hash string
	err := a.db.QueryRowContext(ctx, `SELECT password FROM account WHERE user_id=? AND provider_id='credential'`, userID).Scan(&hash)
	return hash, err
}
func (a *Auth) ChangePassword(ctx context.Context, userID, hash string, now int64) error {
	_, err := a.db.ExecContext(ctx, `UPDATE account SET password=?, updated_at=? WHERE user_id=? AND provider_id='credential'`, hash, now, userID)
	if err == nil {
		_, _ = a.db.ExecContext(ctx, `DELETE FROM session WHERE user_id=?`, userID)
	}
	return err
}
func (a *Auth) CreateSession(ctx context.Context, s *model.Session, now int64, ip, agent string) error {
	_, err := a.db.ExecContext(ctx, `INSERT INTO session (id,expires_at,token,created_at,updated_at,ip_address,user_agent,user_id) VALUES (?,?,?,?,?,?,?,?)`, s.ID, s.ExpiresAt.UnixMilli(), s.Token, now, now, ip, agent, s.User.ID)
	return err
}
func (a *Auth) ListUsers(ctx context.Context) ([]map[string]any, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT id, name, email, role, created_at FROM "user" ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []map[string]any{}
	for rows.Next() {
		var id, name, email, role string
		var created int64
		if err := rows.Scan(&id, &name, &email, &role, &created); err != nil {
			return nil, err
		}
		users = append(users, map[string]any{"id": id, "name": name, "email": email, "role": role, "createdAt": time.UnixMilli(created).UTC().Format(time.RFC3339)})
	}
	return users, rows.Err()
}
