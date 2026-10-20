package api

import (
	"net/http"

	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
)

func (s *Server) listServers(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	list, err := s.Servers.List(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if list == nil {
		list = []model.ManagedServer{}
	}
	mode := s.Executor.Mode(serverctx.ServerID(r.Context()))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"servers":        list,
		"managedServers": list,
		"activeServerId": serverctx.ServerID(r.Context()),
		"executorMode":   mode,
		"isRemote":       serverctx.ServerID(r.Context()) != serverctx.LocalServerID,
	})
}

func (s *Server) createServer(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		Name, Host, Username, AuthType, DokkuBin, Secret, Password, PrivateKey, Passphrase string
		Port                                                                               int
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	secret := body.Secret
	if secret == "" {
		if body.AuthType == "privateKey" {
			secret = body.PrivateKey
		} else {
			secret = body.Password
		}
	}
	m, err := s.Servers.Create(r.Context(), service.CreateServerInput{
		Name: body.Name, Host: body.Host, Username: body.Username, AuthType: body.AuthType,
		Secret: secret, Passphrase: body.Passphrase, DokkuBin: body.DokkuBin, Port: body.Port,
	}, s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Server added", "server": m})
}

func (s *Server) deleteServer(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	if err := s.Servers.Delete(r.Context(), r.PathValue("id"), s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.Executor.SSH.Forget(r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Server removed"})
}

func (s *Server) selectServer(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		ServerID string `json:"serverId"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	id, _ := s.Servers.ResolveID(r.Context(), body.ServerID)
	httpx.SetActiveServerCookie(w, id, s.Config.SecureCookies())
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Active server updated", "serverId": id})
}
