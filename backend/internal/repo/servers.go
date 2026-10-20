package repo

import (
	"context"
	"database/sql"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/model"
)

type Servers struct{ db *sql.DB }

func NewServers(db *sql.DB) *Servers { return &Servers{db: db} }
func (s *Servers) List(ctx context.Context) ([]model.ManagedServer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, host, port, username, auth_type, dokku_bin, created_at, updated_at FROM servers ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ManagedServer
	for rows.Next() {
		var m model.ManagedServer
		var created, updated int64
		if err := rows.Scan(&m.ID, &m.Name, &m.Host, &m.Port, &m.Username, &m.AuthType, &m.DokkuBin, &created, &updated); err != nil {
			return nil, err
		}
		m.CreatedAt = time.UnixMilli(created).UTC().Format(time.RFC3339)
		m.UpdatedAt = time.UnixMilli(updated).UTC().Format(time.RFC3339)
		out = append(out, m)
	}
	if out == nil {
		out = []model.ManagedServer{}
	}
	return out, rows.Err()
}

func (s *Servers) Insert(ctx context.Context, m model.ManagedServer, cipher string, passphraseCipher *string, createdBy *string, now int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO servers (id, name, host, port, username, auth_type, secret_cipher, passphrase_cipher, dokku_bin, created_by, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, m.ID, m.Name, m.Host, m.Port, m.Username, m.AuthType, cipher, passphraseCipher, m.DokkuBin, createdBy, now, now)
	return err
}
func (s *Servers) Delete(ctx context.Context, id string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM servers WHERE id=?`, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
func (s *Servers) FindID(ctx context.Context, candidate string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM servers WHERE id=?`, candidate).Scan(&id)
	return id, err
}
func (s *Servers) EncryptedCredentials(ctx context.Context, id string) (host string, port int, user, authType, cipher, passphraseCipher, dokkuBin string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT host, port, username, auth_type, secret_cipher, COALESCE(passphrase_cipher, ''), dokku_bin FROM servers WHERE id=?`, id).Scan(&host, &port, &user, &authType, &cipher, &passphraseCipher, &dokkuBin)
	return
}
