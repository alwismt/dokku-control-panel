package api

import (
	"net/http"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
	sshtransport "github.com/alwismt/dokku-control-panel/backend/internal/ssh"
)

func (s *Server) layout(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	activeID := serverctx.ServerID(r.Context())
	managed, _ := s.Servers.List(r.Context())
	servers := []map[string]any{{"id": serverctx.LocalServerID, "name": "Local server", "host": nil, "kind": "local"}}
	active := map[string]any{"id": serverctx.LocalServerID, "name": "Local server", "host": nil, "kind": "local"}
	for _, m := range managed {
		host := m.Host
		servers = append(servers, map[string]any{"id": m.ID, "name": m.Name, "host": host, "kind": "ssh"})
		if m.ID == activeID {
			active = map[string]any{"id": m.ID, "name": m.Name, "host": host, "kind": "ssh"}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": publicUser(sess.User), "activeServer": active, "servers": servers})
}
func (s *Server) serverStatus(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	actor := s.actor(sess)
	activeID := serverctx.ServerID(r.Context())
	server := map[string]any{
		"connected": false, "fixtures": s.Executor.Mode(activeID) == "fixtures", "dokkuVersion": nil,
		"capabilities": map[string]bool{"letsencrypt": false, "postgres": false, "redis": false, "mysql": false, "mariadb": false, "hostShell": false},
		"plugins":      []any{}, "error": nil,
		"sshCommandMode": nil,
		"sshResponseMs":  nil,
		"sshCheckedAt":   nil,
		"sshSessions":    nil,
	}
	checkedAt := time.Now().UTC().Format(time.RFC3339Nano)
	if s.Executor.Mode(activeID) == "ssh" {
		server["sshCheckedAt"] = checkedAt
		server["sshSessions"] = s.Executor.SSHSessionStats(activeID)
	}
	meta := dokku.RequestMeta{Actor: actor.Email, ServerID: activeID}
	probeStarted := time.Now()
	out, versionErr := dokku.RunOp(r.Context(), executor.Adapt(s.Executor), "version", map[string]any{}, meta)
	if s.Executor.Mode(activeID) == "ssh" {
		responseMs := time.Since(probeStarted).Milliseconds()
		server["sshResponseMs"] = responseMs
		server["sshSessions"] = s.Executor.SSHSessionStats(activeID)
	}
	if versionErr == nil {
		ver := dokku.ParseVersion(out)
		caps := map[string]bool{"letsencrypt": false, "postgres": false, "redis": false, "mysql": false, "mariadb": false, "hostShell": true}
		var commandMode any
		if s.Executor.Mode(activeID) == "ssh" {
			mode, err := s.Executor.SSHCommandMode(r.Context(), activeID)
			if err != nil {
				server["error"] = security.SafeErrorMessage(err, "Could not detect SSH command access")
				httpx.WriteJSON(w, http.StatusOK, server)
				return
			}
			commandMode = mode
			caps["hostShell"] = mode == sshtransport.ShellMode
		}
		plugins := []map[string]any{}
		if pout, err := dokku.RunOp(r.Context(), executor.Adapt(s.Executor), "plugin.list", map[string]any{}, meta); err == nil {
			for _, p := range dokku.ParsePluginList(pout) {
				plugins = append(plugins, map[string]any{"name": p.Name, "version": p.Version, "enabled": p.Enabled, "description": p.Description})
				if p.Enabled {
					switch p.Name {
					case "letsencrypt":
						caps["letsencrypt"] = true
					case "postgres", "redis", "mysql", "mariadb":
						caps[p.Name] = true
					}
				}
			}
		}
		server["connected"] = true
		server["fixtures"] = s.Executor.Mode(activeID) == "fixtures"
		server["dokkuVersion"] = ver
		server["capabilities"] = caps
		server["plugins"] = plugins
		server["error"] = nil
		server["sshCommandMode"] = commandMode
		if s.Executor.Mode(activeID) == "ssh" {
			server["sshSessions"] = s.Executor.SSHSessionStats(activeID)
		}
	} else {
		server["error"] = security.SafeErrorMessage(versionErr, "Could not query the Dokku server")
	}
	httpx.WriteJSON(w, http.StatusOK, server)
}
func (s *Server) systemMetrics(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	httpx.WriteJSON(w, http.StatusOK, httpx.Settle(func() (service.SystemMetrics, error) {
		return service.GetActiveSystemMetrics(r.Context(), s.Executor)
	}))
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	actor := s.actor(sess)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"activity": httpx.Settle(func() ([]model.ActivityEntry, error) {
			return s.Activity.List(r.Context(), repo.ListActivityOptions{Limit: 10})
		}),
		"apps":     httpx.Settle(func() ([]model.Application, error) { return s.Apps.List(r.Context(), actor) }),
		"services": httpx.Settle(func() ([]model.ServiceInfo, error) { return s.Stores.List(r.Context(), actor) }),
		"metrics": httpx.Settle(func() (service.SystemMetrics, error) {
			return service.GetActiveSystemMetrics(r.Context(), s.Executor)
		}),
	})
}

func (s *Server) systemStatus(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	metrics := httpx.Settle(func() (service.SystemMetrics, error) {
		return service.GetActiveSystemMetrics(r.Context(), s.Executor)
	})
	meta := dokku.RequestMeta{Actor: sess.User.Email, ServerID: serverctx.ServerID(r.Context())}
	dokkuStatus := map[string]any{"available": false, "error": "unreachable"}
	if out, err := dokku.RunOp(r.Context(), executor.Adapt(s.Executor), "version", map[string]any{}, meta); err == nil {
		dokkuStatus = map[string]any{"available": true, "dokkuVersion": dokku.ParseVersion(out), "fixtures": s.Executor.Mode(meta.ServerID) == "fixtures"}
	} else {
		dokkuStatus["error"] = security.SafeErrorMessage(err, "unreachable")
	}
	mode := s.Executor.Mode(serverctx.ServerID(r.Context()))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"system": metrics, "dokku": dokkuStatus, "executor": map[string]any{"mode": mode}})
}
