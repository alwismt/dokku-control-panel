package service

import (
	"context"
	"fmt"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
	sshtransport "github.com/alwismt/dokku-control-panel/backend/internal/ssh"
)

type Servers struct {
	repository *repo.Servers
	activity   *repo.Activity
	secret     string
}

func (s *Servers) List(ctx context.Context) ([]model.ManagedServer, error) {
	return s.repository.List(ctx)
}

type CreateServerInput struct {
	Name, Host, Username, AuthType, Secret, Passphrase, DokkuBin string
	Port                                                         int
}

func (s *Servers) Create(ctx context.Context, in CreateServerInput, actor *model.Actor) (*model.ManagedServer, error) {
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
	var passphraseCipher *string
	if in.AuthType == "privateKey" {
		if _, err := sshtransport.ParsePrivateKey(in.Secret, in.Passphrase); err != nil {
			return nil, &security.HTTPError{Status: 400, Message: err.Error()}
		}
		if in.Passphrase != "" {
			encrypted, err := security.EncryptSecret(in.Passphrase, s.secret)
			if err != nil {
				return nil, err
			}
			passphraseCipher = &encrypted
		}
	}
	cipher, err := security.EncryptSecret(in.Secret, s.secret)
	if err != nil {
		return nil, err
	}
	id := security.NewID()
	now := time.Now().UnixMilli()
	err = s.repository.Insert(ctx, model.ManagedServer{ID: id, Name: in.Name, Host: in.Host, Port: in.Port, Username: in.Username, AuthType: in.AuthType, DokkuBin: in.DokkuBin}, cipher, passphraseCipher, actorID(actor), now)
	if err != nil {
		return nil, err
	}
	LogActivity(ctx, s.activity, ActivityInput{Action: "server.create", ResourceType: "server", ResourceName: in.Name, Actor: actor, Result: "success"})
	return &model.ManagedServer{ID: id, Name: in.Name, Host: in.Host, Port: in.Port, Username: in.Username, AuthType: in.AuthType, DokkuBin: in.DokkuBin,
		CreatedAt: time.UnixMilli(now).UTC().Format(time.RFC3339), UpdatedAt: time.UnixMilli(now).UTC().Format(time.RFC3339)}, nil
}

func (s *Servers) Delete(ctx context.Context, id string, actor *model.Actor) error {
	if id == serverctx.LocalServerID {
		return &security.HTTPError{Status: 400, Message: "Cannot delete local server"}
	}
	n, err := s.repository.Delete(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return &security.HTTPError{Status: 404, Message: "Server not found"}
	}
	LogActivity(ctx, s.activity, ActivityInput{Action: "server.delete", ResourceType: "server", ResourceName: id, Actor: actor, Result: "success"})
	return nil
}

func (s *Servers) ResolveID(ctx context.Context, candidate string) (string, error) {
	if candidate == "" || candidate == serverctx.LocalServerID {
		return serverctx.LocalServerID, nil
	}
	id, err := s.repository.FindID(ctx, candidate)
	if err != nil {
		return serverctx.LocalServerID, nil
	}
	return id, nil
}

func (s *Servers) Credentials(ctx context.Context, id string) (host string, port int, user, authType, secret, passphrase, dokkuBin string, err error) {
	var cipher, passphraseCipher string
	host, port, user, authType, cipher, passphraseCipher, dokkuBin, err = s.repository.EncryptedCredentials(ctx, id)
	if err != nil {
		return
	}
	secret, err = security.DecryptSecret(cipher, s.secret)
	if err == nil && passphraseCipher != "" {
		passphrase, err = security.DecryptSecret(passphraseCipher, s.secret)
	}
	return
}

// SSHTarget resolves only saved server records; credentials never enter API responses.
func (s *Servers) SSHTarget(ctx context.Context, id string) (executor.SSHTarget, error) {
	host, port, user, authType, secret, passphrase, bin, err := s.Credentials(ctx, id)
	if err != nil {
		return executor.SSHTarget{}, fmt.Errorf("Could not load SSH credentials for selected server")
	}
	target := executor.SSHTarget{Host: host, Port: port, Username: user, DokkuBin: bin}
	switch authType {
	case "privateKey":
		target.PrivateKey = secret
		target.Passphrase = passphrase
	case "password":
		target.Password = secret
	default:
		return executor.SSHTarget{}, fmt.Errorf("Unsupported SSH authentication type")
	}
	return target, nil
}

func NewServers(repository *repo.Servers, activity *repo.Activity, secret string) *Servers {
	return &Servers{repository: repository, activity: activity, secret: secret}
}
