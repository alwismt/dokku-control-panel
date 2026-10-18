package services

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"net/http"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

const ActiveServerCookie = "dokku-panel-server"

type ManagedServer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Username  string `json:"username"`
	AuthType  string `json:"authType"`
	DokkuBin  string `json:"dokkuBin"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type Servers struct {
	DB     *sql.DB
	Secret string
	Secure bool
}

func (s *Servers) List(ctx context.Context) ([]ManagedServer, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, host, port, username, auth_type, dokku_bin, created_at, updated_at FROM servers ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ManagedServer
	for rows.Next() {
		var m ManagedServer
		var created, updated int64
		if err := rows.Scan(&m.ID, &m.Name, &m.Host, &m.Port, &m.Username, &m.AuthType, &m.DokkuBin, &created, &updated); err != nil {
			return nil, err
		}
		m.CreatedAt = time.UnixMilli(created).UTC().Format(time.RFC3339)
		m.UpdatedAt = time.UnixMilli(updated).UTC().Format(time.RFC3339)
		out = append(out, m)
	}
	if out == nil {
		out = []ManagedServer{}
	}
	return out, rows.Err()
}

type CreateServerInput struct {
	Name, Host, Username, AuthType, Secret, DokkuBin string
	Port                                             int
}

func (s *Servers) Create(ctx context.Context, in CreateServerInput, actor *Actor) (*ManagedServer, error) {
	if in.Name == "" || in.Host == "" || in.Username == "" || in.Secret == "" {
		return nil, &security.HTTPError{Status: 400, Message: "Missing required fields"}
	}
	if in.Port <= 0 {
		in.Port = 22
	}
	if in.DokkuBin == "" {
		in.DokkuBin = "/usr/bin/dokku"
	}
	if in.AuthType != "password" && in.AuthType != "privateKey" {
		return nil, &security.HTTPError{Status: 400, Message: "Invalid auth type"}
	}
	cipher, err := security.EncryptSecret(in.Secret, s.Secret)
	if err != nil {
		return nil, err
	}
	id := security.NewID()
	now := time.Now().UnixMilli()
	_, err = s.DB.ExecContext(ctx, `INSERT INTO servers (id, name, host, port, username, auth_type, secret_cipher, dokku_bin, created_by, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, id, in.Name, in.Host, in.Port, in.Username, in.AuthType, cipher, in.DokkuBin, actorID(actor), now, now)
	if err != nil {
		return nil, err
	}
	LogActivity(ctx, s.DB, ActivityInput{Action: "server.create", ResourceType: "server", ResourceName: in.Name, Actor: actor, Result: "success"})
	return &ManagedServer{ID: id, Name: in.Name, Host: in.Host, Port: in.Port, Username: in.Username, AuthType: in.AuthType, DokkuBin: in.DokkuBin,
		CreatedAt: time.UnixMilli(now).UTC().Format(time.RFC3339), UpdatedAt: time.UnixMilli(now).UTC().Format(time.RFC3339)}, nil
}

func (s *Servers) Delete(ctx context.Context, id string, actor *Actor) error {
	if id == serverctx.LocalServerID {
		return &security.HTTPError{Status: 400, Message: "Cannot delete local server"}
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM servers WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return &security.HTTPError{Status: 404, Message: "Server not found"}
	}
	LogActivity(ctx, s.DB, ActivityInput{Action: "server.delete", ResourceType: "server", ResourceName: id, Actor: actor, Result: "success"})
	return nil
}

func (s *Servers) ResolveID(ctx context.Context, candidate string) (string, error) {
	if candidate == "" || candidate == serverctx.LocalServerID {
		return serverctx.LocalServerID, nil
	}
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM servers WHERE id=?`, candidate).Scan(&id)
	if err != nil {
		return serverctx.LocalServerID, nil
	}
	return id, nil
}

func (s *Servers) Credentials(ctx context.Context, id string) (host string, port int, user, authType, secret, dokkuBin string, err error) {
	var cipher string
	err = s.DB.QueryRowContext(ctx, `SELECT host, port, username, auth_type, secret_cipher, dokku_bin FROM servers WHERE id=?`, id).
		Scan(&host, &port, &user, &authType, &cipher, &dokkuBin)
	if err != nil {
		return
	}
	secret, err = security.DecryptSecret(cipher, s.Secret)
	return
}

func (s *Servers) SetActiveCookie(w http.ResponseWriter, id string) {
	http.SetCookie(w, &http.Cookie{
		Name: ActiveServerCookie, Value: id, Path: "/", MaxAge: 60 * 60 * 24 * 365,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.Secure,
	})
}

func ActiveServerFromRequest(r *http.Request) string {
	c, err := r.Cookie(ActiveServerCookie)
	if err != nil || c.Value == "" {
		return serverctx.LocalServerID
	}
	return c.Value
}

// SSHTarget resolves only saved server records; credentials never enter API responses.
func (s *Servers) SSHTarget(ctx context.Context, id string) (executor.SSHTarget, error) {
	host, port, user, authType, secret, bin, err := s.Credentials(ctx, id)
	if err != nil {
		return executor.SSHTarget{}, fmt.Errorf("Could not load SSH credentials for selected server")
	}
	target := executor.SSHTarget{Host: host, Port: port, Username: user, DokkuBin: bin}
	switch authType {
	case "privateKey":
		target.PrivateKey = secret
	case "password":
		target.Password = secret
	default:
		return executor.SSHTarget{}, fmt.Errorf("Unsupported SSH authentication type")
	}
	return target, nil
}
