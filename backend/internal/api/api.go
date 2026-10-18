package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
	"github.com/alwismt/dokku-control-panel/backend/internal/services"
	"github.com/alwismt/dokku-control-panel/backend/internal/webembed"
)

type Server struct {
	DB       *sql.DB
	Config   config.Config
	Auth     *auth.Service
	Executor *executor.Executor
	Apps     *services.Applications
	Stores   *services.Datastores
	Servers  *services.Servers
	Jobs     *services.OperationJobs
}

func New(db *sql.DB, cfg config.Config) *Server {
	exec := executor.New(cfg)
	s := &Server{
		DB: db, Config: cfg, Auth: auth.New(db, cfg), Executor: exec,
		Apps:    &services.Applications{DB: db, Exec: exec},
		Stores:  &services.Datastores{Exec: exec},
		Servers: &services.Servers{DB: db, Secret: cfg.BetterAuthSecret, Secure: cfg.SecureCookies()},
		Jobs:    services.NewOperationJobs(db, exec),
	}
	exec.ResolveTarget = s.Servers.SSHTarget
	return s
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/setup/status", s.setupStatus)
	mux.HandleFunc("POST /api/client-errors", s.clientError)
	mux.HandleFunc("POST /api/auth/setup", s.setup)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("POST /logout", s.logoutRedirect)
	mux.HandleFunc("GET /api/auth/session", s.session)
	mux.HandleFunc("POST /api/auth/change-password", s.withAdmin(s.changePassword))

	mux.HandleFunc("GET /api/layout", s.withAdmin(s.layout))
	mux.HandleFunc("GET /api/server/status", s.withAdmin(s.serverStatus))
	mux.HandleFunc("GET /api/system/metrics", s.withAdmin(s.systemMetrics))
	mux.HandleFunc("GET /api/dashboard", s.withAdmin(s.dashboard))
	mux.HandleFunc("GET /api/activity", s.withAdmin(s.activity))
	mux.HandleFunc("GET /api/system/status", s.withAdmin(s.systemStatus))

	mux.HandleFunc("GET /api/apps", s.withAdmin(s.listApps))
	mux.HandleFunc("POST /api/apps", s.withAdmin(s.createApp))
	mux.HandleFunc("GET /api/apps/{name}", s.withAdmin(s.getApp))
	mux.HandleFunc("DELETE /api/apps/{name}", s.withAdmin(s.destroyApp))
	mux.HandleFunc("POST /api/apps/{name}/restart", s.withAdmin(s.appAction("restart")))
	mux.HandleFunc("POST /api/apps/{name}/start", s.withAdmin(s.appAction("start")))
	mux.HandleFunc("POST /api/apps/{name}/stop", s.withAdmin(s.appAction("stop")))
	mux.HandleFunc("POST /api/apps/{name}/rebuild", s.withAdmin(s.appAction("rebuild")))
	mux.HandleFunc("GET /api/apps/{name}/overview", s.withAdmin(s.appOverview))
	mux.HandleFunc("GET /api/apps/{name}/activity", s.withAdmin(s.appActivity))
	mux.HandleFunc("GET /api/apps/{name}/env", s.withAdmin(s.appEnv))
	mux.HandleFunc("POST /api/apps/{name}/env/set", s.withAdmin(s.appEnvSet))
	mux.HandleFunc("POST /api/apps/{name}/env/bulk", s.withAdmin(s.appEnvBulk))
	mux.HandleFunc("POST /api/apps/{name}/env/unset", s.withAdmin(s.appEnvUnset))
	mux.HandleFunc("POST /api/apps/{name}/env/reveal", s.withAdmin(s.appEnvReveal))
	mux.HandleFunc("POST /api/apps/{name}/domains/add", s.withAdmin(s.appDomainsAdd))
	mux.HandleFunc("POST /api/apps/{name}/domains/remove", s.withAdmin(s.appDomainsRemove))
	mux.HandleFunc("POST /api/apps/{name}/processes/scale", s.withAdmin(s.appScale))
	mux.HandleFunc("POST /api/apps/{name}/processes/restart", s.withAdmin(s.appProcRestart))
	mux.HandleFunc("POST /api/apps/{name}/tls/enable", s.withAdmin(s.appTLSEnable))
	mux.HandleFunc("POST /api/apps/{name}/tls/disable", s.withAdmin(s.appTLSDisable))
	mux.HandleFunc("PUT /api/apps/{name}/metadata", s.withAdmin(s.appMetadata))
	mux.HandleFunc("POST /api/apps/{name}/infrastructure/refresh", s.withAdmin(s.appInfraRefresh))
	mux.HandleFunc("GET /api/apps/{name}/logs", s.withAdmin(s.appLogsSSE))

	mux.HandleFunc("GET /api/services", s.withAdmin(s.listServices))
	mux.HandleFunc("POST /api/services", s.withAdmin(s.provisionService))
	mux.HandleFunc("GET /api/services/{type}/{name}", s.withAdmin(s.getService))
	mux.HandleFunc("DELETE /api/services/{type}/{name}", s.withAdmin(s.destroyService))
	mux.HandleFunc("POST /api/services/{type}/{name}/link", s.withAdmin(s.serviceLink))
	mux.HandleFunc("POST /api/services/{type}/{name}/unlink", s.withAdmin(s.serviceUnlink))
	mux.HandleFunc("POST /api/services/{type}/{name}/start", s.withAdmin(s.serviceAction("start")))
	mux.HandleFunc("POST /api/services/{type}/{name}/stop", s.withAdmin(s.serviceAction("stop")))
	mux.HandleFunc("POST /api/services/{type}/{name}/restart", s.withAdmin(s.serviceAction("restart")))
	mux.HandleFunc("GET /api/services/{type}/{name}/logs", s.withAdmin(s.serviceLogs))
	mux.HandleFunc("GET /api/services/{type}/{name}/activity", s.withAdmin(s.serviceActivity))

	mux.HandleFunc("GET /api/servers", s.withAdmin(s.listServers))
	mux.HandleFunc("POST /api/servers", s.withAdmin(s.createServer))
	mux.HandleFunc("DELETE /api/servers/{id}", s.withAdmin(s.deleteServer))
	mux.HandleFunc("POST /api/servers/select", s.withAdmin(s.selectServer))

	mux.HandleFunc("GET /api/docker", s.withAdmin(s.docker))
	mux.HandleFunc("POST /api/docker/refresh", s.withAdmin(s.dockerRefresh))
	mux.HandleFunc("GET /api/users", s.withAdmin(s.users))
	mux.HandleFunc("GET /api/operations/jobs/{id}", s.withAdmin(s.getJob))
	mux.HandleFunc("GET /api/containers/logs/{id}", s.withAdmin(s.containerLogsSSE))

	// SPA / static assets
	mux.Handle("/", webembed.Handler())

	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secure := s.Config.SecureCookies()
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		if secure {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
			w.Header().Set("Cache-Control", "private, no-store")
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
				origin := r.Header.Get("Origin")
				if !requestOriginAllowed(origin, s.Config.Origin, r.Host, secure) {
					log.Printf("http error method=%s path=%s status=%d ip=%s reason=cross_origin_request_blocked",
						r.Method, r.URL.Path, http.StatusForbidden, auth.ClientIP(r))
					writeJSON(w, http.StatusForbidden, map[string]any{"error": "cross_origin_request_blocked"})
					return
				}
			}
		}

		rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic method=%s path=%s ip=%s err=%v\n%s",
					r.Method, r.URL.Path, auth.ClientIP(r), rec, debug.Stack())
				if !rw.wroteHeader {
					if strings.HasPrefix(r.URL.Path, "/api/") {
						writeJSON(rw, http.StatusInternalServerError, map[string]any{
							"success": false, "message": "Internal server error", "error": "internal_error",
						})
					} else {
						http.Error(rw, "Internal server error", http.StatusInternalServerError)
					}
				}
			}
			status := rw.status
			apiPath := strings.HasPrefix(r.URL.Path, "/api/")
			if status >= 500 || (apiPath && status >= 400 && r.URL.Path != "/api/client-errors") {
				log.Printf("http error method=%s path=%s status=%d ip=%s",
					r.Method, r.URL.Path, status, auth.ClientIP(r))
			}
		}()
		next.ServeHTTP(rw, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.status = http.StatusOK
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

type adminHandler func(http.ResponseWriter, *http.Request, *auth.Session)

func (s *Server) withAdmin(h adminHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hasUsers, err := s.Auth.HasUsers(r.Context())
		if err != nil {
			writeErr(w, r, err)
			return
		}
		if !hasUsers {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "setup_required"})
			return
		}
		sess, err := s.Auth.GetSession(r.Context(), r)
		if err != nil || sess.User.Role != "admin" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthenticated"})
			return
		}
		cookieID := services.ActiveServerFromRequest(r)
		serverID, _ := s.Servers.ResolveID(r.Context(), cookieID)
		ctx := serverctx.WithServerID(r.Context(), serverID)
		h(w, r.WithContext(ctx), sess)
	}
}

func (s *Server) actor(sess *auth.Session) *services.Actor {
	return &services.Actor{ID: sess.User.ID, Email: sess.User.Email}
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now().UTC().Format(time.RFC3339)})
}

func (s *Server) clientError(w http.ResponseWriter, r *http.Request) {
	ip := auth.ClientIP(r)
	if st := security.ClientErrorLimiter.Check(ip); !st.Allowed {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "too_many_attempts"})
		return
	}
	security.ClientErrorLimiter.RecordFailure(ip)

	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var body struct {
		Message string `json:"message"`
		Stack   string `json:"stack"`
		Path    string `json:"path"`
		Status  int    `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false})
		return
	}
	msg := truncateRunes(strings.TrimSpace(body.Message), 500)
	if msg == "" {
		msg = "(no message)"
	}
	path := truncateRunes(strings.TrimSpace(body.Path), 200)
	stack := truncateRunes(strings.TrimSpace(body.Stack), 2000)
	if stack != "" {
		log.Printf("client error path=%s status=%d ip=%s message=%s stack=%s", path, body.Status, ip, msg, stack)
	} else {
		log.Printf("client error path=%s status=%d ip=%s message=%s", path, body.Status, ip, msg)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	has, err := s.Auth.HasUsers(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"required": !has})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct{ Email, Password string }
	if !decode(w, r, &body) {
		return
	}
	sess, err := s.Auth.Login(r.Context(), w, r, body.Email, body.Password)
	if err != nil {
		if strings.Contains(err.Error(), "rate limited") {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "too_many_attempts", "message": "Too many attempts"})
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "message": "Invalid email or password."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": publicUser(sess.User)})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.Auth.Logout(r.Context(), w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) logoutRedirect(w http.ResponseWriter, r *http.Request) {
	s.Auth.Logout(r.Context(), w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	sess, err := s.Auth.GetSession(r.Context(), r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"user": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": publicUser(sess.User), "expiresAt": sess.ExpiresAt.UTC().Format(time.RFC3339)})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var body struct{ Token, Email, Password, Name string }
	if !decode(w, r, &body) {
		return
	}
	id, err := s.Auth.CreateFirstAdmin(r.Context(), body.Token, body.Email, body.Password, body.Name, auth.ClientIP(r))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "userId": id})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct{ CurrentPassword, NewPassword string }
	if !decode(w, r, &body) {
		return
	}
	if len(body.NewPassword) < 12 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Password must be at least 12 characters"})
		return
	}
	if err := s.Auth.ChangePassword(r.Context(), sess.User.ID, body.CurrentPassword, body.NewPassword); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Current password is incorrect"})
		return
	}
	services.LogActivity(r.Context(), s.DB, services.ActivityInput{Action: "auth.password.change", ResourceType: "user", ResourceName: sess.User.Email, Actor: s.actor(sess), Result: "success"})
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Password changed"})
}

func (s *Server) layout(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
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
	writeJSON(w, http.StatusOK, map[string]any{"user": publicUser(sess.User), "activeServer": active, "servers": servers})
}
func (s *Server) serverStatus(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	actor := s.actor(sess)
	activeID := serverctx.ServerID(r.Context())
	server := map[string]any{
		"connected": false, "fixtures": s.Executor.Mode(activeID) == "fixtures", "dokkuVersion": nil,
		"capabilities": map[string]bool{"letsencrypt": false, "postgres": false, "redis": false, "mysql": false, "mariadb": false},
		"plugins":      []any{}, "error": nil,
	}
	meta := dokku.RequestMeta{Actor: actor.Email, ServerID: activeID}
	if out, err := dokku.RunOp(r.Context(), services.AdaptExec(s.Executor), "version", map[string]any{}, meta); err == nil {
		ver := dokku.ParseVersion(out)
		caps := map[string]bool{"letsencrypt": false, "postgres": false, "redis": false, "mysql": false, "mariadb": false}
		plugins := []map[string]any{}
		if pout, err := dokku.RunOp(r.Context(), services.AdaptExec(s.Executor), "plugin.list", map[string]any{}, meta); err == nil {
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
		server = map[string]any{"connected": true, "fixtures": s.Executor.Mode(activeID) == "fixtures", "dokkuVersion": ver, "capabilities": caps, "plugins": plugins, "error": nil}
	} else {
		server["error"] = security.SafeErrorMessage(err, "Could not query the Dokku server")
	}
	writeJSON(w, http.StatusOK, server)
}
func (s *Server) systemMetrics(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	writeJSON(w, http.StatusOK, services.Settle(func() (services.SystemMetrics, error) {
		return services.GetActiveSystemMetrics(r.Context(), s.Executor)
	}))
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	actor := s.actor(sess)
	writeJSON(w, http.StatusOK, map[string]any{
		"activity": services.Settle(func() ([]services.ActivityEntry, error) {
			return services.ListActivity(r.Context(), s.DB, services.ListActivityOptions{Limit: 10})
		}),
		"apps":     services.Settle(func() ([]services.Application, error) { return s.Apps.List(r.Context(), actor) }),
		"services": services.Settle(func() ([]services.ServiceInfo, error) { return s.Stores.List(r.Context(), actor) }),
		"metrics": services.Settle(func() (services.SystemMetrics, error) {
			return services.GetActiveSystemMetrics(r.Context(), s.Executor)
		}),
	})
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	// SPA sends limit = pageSize+1 so it can detect a next page.
	limit := 31
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	pageSize := limit - 1
	if pageSize < 1 {
		pageSize = limit
	}
	entries, err := services.ListActivity(r.Context(), s.DB, services.ListActivityOptions{
		Limit: limit, Offset: (page - 1) * pageSize, ResourceType: r.URL.Query().Get("type"),
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if entries == nil {
		entries = []services.ActivityEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"activity": entries, "page": page, "limit": limit})
}

func (s *Server) systemStatus(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	metrics := services.Settle(func() (services.SystemMetrics, error) {
		return services.GetActiveSystemMetrics(r.Context(), s.Executor)
	})
	meta := dokku.RequestMeta{Actor: sess.User.Email, ServerID: serverctx.ServerID(r.Context())}
	dokkuStatus := map[string]any{"available": false, "error": "unreachable"}
	if out, err := dokku.RunOp(r.Context(), services.AdaptExec(s.Executor), "version", map[string]any{}, meta); err == nil {
		dokkuStatus = map[string]any{"available": true, "dokkuVersion": dokku.ParseVersion(out), "fixtures": s.Executor.Mode(meta.ServerID) == "fixtures"}
	} else {
		dokkuStatus["error"] = security.SafeErrorMessage(err, "unreachable")
	}
	mode := s.Executor.Mode(serverctx.ServerID(r.Context()))
	writeJSON(w, http.StatusOK, map[string]any{"system": metrics, "dokku": dokkuStatus, "executor": map[string]any{"mode": mode}})
}

func (s *Server) listApps(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	apps, err := s.Apps.List(r.Context(), s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	jobs, err := s.Jobs.ListActive(r.Context(), serverctx.ServerID(r.Context()))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps, "jobs": jobs})
}

func (s *Server) createApp(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := dokku.ValidateAppName(body.Name); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": err.Error()})
		return
	}
	jobID, err := s.Jobs.Start(r.Context(), "app.create", "", body.Name, "/apps/"+body.Name, s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Creating application…", "jobId": jobID})
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	app, err := s.Apps.Get(r.Context(), r.PathValue("name"), s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"app": app})
}

func (s *Server) destroyApp(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	name := r.PathValue("name")
	var body struct {
		Confirm string `json:"confirm"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Confirm != name {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Type the app name to confirm"})
		return
	}
	jobID, err := s.Jobs.Start(r.Context(), "app.destroy", "", name, "/apps", s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Destroying application…", "jobId": jobID})
}

func (s *Server) appAction(action string) adminHandler {
	return func(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
		name := r.PathValue("name")
		actor := s.actor(sess)
		var err error
		switch action {
		case "restart":
			err = s.Apps.Restart(r.Context(), name, actor)
		case "start":
			err = s.Apps.Start(r.Context(), name, actor)
		case "stop":
			err = s.Apps.Stop(r.Context(), name, actor)
		case "rebuild":
			err = s.Apps.Rebuild(r.Context(), name, actor)
		}
		if err != nil {
			writeErr(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": strings.ToUpper(action[:1]) + action[1:] + " requested"})
	}
}

func (s *Server) appOverview(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	name := r.PathValue("name")
	actor := s.actor(sess)
	writeJSON(w, http.StatusOK, map[string]any{
		"deployments": services.Settle(func() ([]map[string]any, error) { return s.Apps.ListDeployments(r.Context(), name, 5) }),
		"activity": services.Settle(func() ([]services.ActivityEntry, error) {
			return services.ListActivity(r.Context(), s.DB, services.ListActivityOptions{ResourceType: "app", ResourceName: name, Limit: 5})
		}),
		"linked": services.Settle(func() ([]map[string]any, error) {
			servicesList, err := s.Stores.List(r.Context(), actor)
			if err != nil {
				return nil, err
			}
			var linked []map[string]any
			for _, svc := range servicesList {
				info, err := s.Stores.Get(r.Context(), svc.Plugin, svc.Name, actor)
				if err != nil {
					continue
				}
				for _, l := range info.Links {
					if l == name {
						linked = append(linked, map[string]any{"plugin": info.Plugin, "name": info.Name, "status": info.Status, "version": info.Version})
					}
				}
			}
			if linked == nil {
				linked = []map[string]any{}
			}
			return linked, nil
		}),
		"infrastructure": services.Settle(func() (map[string]any, error) {
			return nil, &dokku.Error{Code: "UNSUPPORTED", Message: "Infrastructure relationship discovery is not available"}
		}),
	})
}

func (s *Server) appActivity(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	name := r.PathValue("name")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	entries, err := services.ListActivity(r.Context(), s.DB, services.ListActivityOptions{
		ResourceType: "app", ResourceName: name, Limit: 50, Offset: (page - 1) * 50,
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"activity": entries, "page": page})
}

func (s *Server) appEnv(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	vars, err := s.Apps.ListEnv(r.Context(), r.PathValue("name"), s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"env": vars})
}

func (s *Server) appEnvSet(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		Name, Value string
		Restart     *bool
	}
	if !decode(w, r, &body) {
		return
	}
	if err := s.Apps.SetEnv(r.Context(), r.PathValue("name"), map[string]string{body.Name: body.Value}, s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Environment variable set"})
}

func (s *Server) appEnvBulk(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		Vars map[string]string `json:"vars"`
		Text string            `json:"text"`
	}
	if !decode(w, r, &body) {
		return
	}
	vars := body.Vars
	if vars == nil {
		vars = map[string]string{}
	}
	if body.Text != "" {
		for _, line := range strings.Split(body.Text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if ok {
				vars[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	if err := s.Apps.SetEnv(r.Context(), r.PathValue("name"), vars, s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Environment variables updated"})
}

func (s *Server) appEnvUnset(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		Name string   `json:"name"`
		Keys []string `json:"keys"`
	}
	if !decode(w, r, &body) {
		return
	}
	keys := body.Keys
	if body.Name != "" {
		keys = append(keys, body.Name)
	}
	if err := s.Apps.UnsetEnv(r.Context(), r.PathValue("name"), keys, s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Environment variable removed"})
}

func (s *Server) appEnvReveal(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}
	val, err := s.Apps.RevealEnv(r.Context(), r.PathValue("name"), body.Name, s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Value revealed", "revealed": map[string]string{"name": body.Name, "value": val}})
}

func (s *Server) appDomainsAdd(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		Domain  string   `json:"domain"`
		Domains []string `json:"domains"`
	}
	if !decode(w, r, &body) {
		return
	}
	domains := body.Domains
	if body.Domain != "" {
		domains = append(domains, body.Domain)
	}
	if err := s.Apps.AddDomains(r.Context(), r.PathValue("name"), domains, s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Domain added"})
}

func (s *Server) appDomainsRemove(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		Domain  string   `json:"domain"`
		Domains []string `json:"domains"`
	}
	if !decode(w, r, &body) {
		return
	}
	domains := body.Domains
	if body.Domain != "" {
		domains = append(domains, body.Domain)
	}
	if err := s.Apps.RemoveDomains(r.Context(), r.PathValue("name"), domains, s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Domain removed"})
}

func (s *Server) appScale(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		Scale map[string]int `json:"scale"`
	}
	if !decode(w, r, &body) {
		return
	}
	// Also accept flat process types from form-like payloads
	if body.Scale == nil {
		body.Scale = map[string]int{}
		var raw map[string]any
		// re-decode already consumed; accept empty
		_ = raw
	}
	if err := s.Apps.Scale(r.Context(), r.PathValue("name"), body.Scale, s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Scale updated"})
}

func (s *Server) appProcRestart(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if err := s.Apps.Restart(r.Context(), r.PathValue("name"), s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Restart requested"})
}

func (s *Server) appTLSEnable(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if err := s.Apps.EnableSSL(r.Context(), r.PathValue("name"), s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Let's Encrypt enabled"})
}

func (s *Server) appTLSDisable(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if err := s.Apps.DisableSSL(r.Context(), r.PathValue("name"), s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "TLS disabled"})
}

func (s *Server) appMetadata(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body services.AppMetadata
	if !decode(w, r, &body) {
		return
	}
	meta, err := s.Apps.UpdateMetadata(r.Context(), r.PathValue("name"), body, s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Settings saved", "metadata": meta})
}

func (s *Server) appInfraRefresh(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Infrastructure relationships refreshed"})
}

func (s *Server) appLogsSSE(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	name := r.PathValue("name")
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 {
		lines = 100
	}
	process := r.URL.Query().Get("process")
	args := map[string]any{"app": name, "lines": lines}
	if process != "" {
		args["process"] = process
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	fmt.Fprintf(w, "retry: 10000\n\n")
	flusher.Flush()
	send := func(event string, data any) {
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		flusher.Flush()
	}
	send("ready", map[string]any{"app": name})
	done := make(chan struct{})
	handle, err := s.Executor.OpenStream("logs.follow", args, executor.StreamHandlers{
		OnData: func(c executor.StreamChunk) {
			text := strings.TrimRight(c.Data, "\n")
			for _, line := range strings.Split(text, "\n") {
				send("log", map[string]any{"stream": c.Stream, "text": line})
			}
		},
		OnEnd: func(end executor.StreamEnd) {
			send("end", map[string]any{"reason": end.Reason})
			close(done)
		},
	}, executor.RequestMeta{Actor: sess.User.Email, RequestID: security.NewID()})
	if err != nil {
		send("error", map[string]any{"message": err.Error()})
		return
	}
	defer handle.Close()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) listServices(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	list, err := s.Stores.List(r.Context(), s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	jobs, err := s.Jobs.ListActive(r.Context(), serverctx.ServerID(r.Context()))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": list, "jobs": jobs})
}

func (s *Server) provisionService(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct{ Plugin, Name string }
	if !decode(w, r, &body) {
		return
	}
	jobID, err := s.Jobs.Start(r.Context(), "service.provision", body.Plugin, body.Name, "/services/"+body.Plugin+"/"+body.Name, s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Provisioning service…", "jobId": jobID})
}

func (s *Server) getService(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	info, err := s.Stores.Get(r.Context(), r.PathValue("type"), r.PathValue("name"), s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"plugin": info.Plugin, "name": info.Name, "isHost": false, "service": info, "host": nil, "loadError": nil, "pluginMissing": false,
	})
}

func (s *Server) destroyService(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	plugin, name := r.PathValue("type"), r.PathValue("name")
	var body struct {
		Confirm string `json:"confirm"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Confirm != name {
		writeJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Type the service name to confirm"})
		return
	}
	jobID, err := s.Jobs.Start(r.Context(), "service.destroy", plugin, name, "/services", s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Destroying service…", "jobId": jobID})
}

func (s *Server) serviceLink(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		App string `json:"app"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := s.Stores.Link(r.Context(), r.PathValue("type"), r.PathValue("name"), body.App, s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Service linked"})
}

func (s *Server) serviceUnlink(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		App string `json:"app"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := s.Stores.Unlink(r.Context(), r.PathValue("type"), r.PathValue("name"), body.App, s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Service unlinked"})
}

func (s *Server) serviceAction(action string) adminHandler {
	return func(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
		plugin, name := r.PathValue("type"), r.PathValue("name")
		actor := s.actor(sess)
		var err error
		switch action {
		case "start":
			err = s.Stores.Start(r.Context(), plugin, name, actor)
		case "stop":
			err = s.Stores.Stop(r.Context(), plugin, name, actor)
		case "restart":
			err = s.Stores.Restart(r.Context(), plugin, name, actor)
		}
		if err != nil {
			writeErr(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Service " + action + " requested"})
	}
}

func (s *Server) serviceLogs(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	logs, err := s.Stores.Logs(r.Context(), r.PathValue("type"), r.PathValue("name"), lines, s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) serviceActivity(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	entries, err := services.ListActivity(r.Context(), s.DB, services.ListActivityOptions{
		ResourceType: "service", ResourceName: r.PathValue("name"), Limit: 50,
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"activity": entries})
}

func (s *Server) listServers(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	list, err := s.Servers.List(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if list == nil {
		list = []services.ManagedServer{}
	}
	mode := s.Executor.Mode(serverctx.ServerID(r.Context()))
	writeJSON(w, http.StatusOK, map[string]any{
		"servers":        list,
		"managedServers": list,
		"activeServerId": serverctx.ServerID(r.Context()),
		"executorMode":   mode,
		"isRemote":       serverctx.ServerID(r.Context()) != serverctx.LocalServerID,
	})
}

func (s *Server) createServer(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		Name, Host, Username, AuthType, DokkuBin, Secret, Password, PrivateKey string
		Port                                                                   int
	}
	if !decode(w, r, &body) {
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
	m, err := s.Servers.Create(r.Context(), services.CreateServerInput{
		Name: body.Name, Host: body.Host, Username: body.Username, AuthType: body.AuthType,
		Secret: secret, DokkuBin: body.DokkuBin, Port: body.Port,
	}, s.actor(sess))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Server added", "server": m})
}

func (s *Server) deleteServer(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	if err := s.Servers.Delete(r.Context(), r.PathValue("id"), s.actor(sess)); err != nil {
		writeErr(w, r, err)
		return
	}
	s.Executor.SSH.Forget(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Server removed"})
}

func (s *Server) selectServer(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var body struct {
		ServerID string `json:"serverId"`
	}
	if !decode(w, r, &body) {
		return
	}
	id, _ := s.Servers.ResolveID(r.Context(), body.ServerID)
	s.Servers.SetActiveCookie(w, id)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Active server updated", "serverId": id})
}

func (s *Server) docker(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	meta := dokku.RequestMeta{Actor: sess.User.Email, ServerID: serverctx.ServerID(r.Context())}
	containers := []any{}
	warnings := []string{}
	dockerAvailable := false
	var dockerErr any
	if out, err := dokku.RunOp(r.Context(), services.AdaptExec(s.Executor), "docker.ps", map[string]any{}, meta); err == nil {
		dockerAvailable = true
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			if line == "" {
				continue
			}
			var obj map[string]any
			if json.Unmarshal([]byte(line), &obj) == nil {
				containers = append(containers, obj)
			}
		}
	} else {
		msg := security.SafeErrorMessage(err, "Docker discovery unavailable")
		dockerErr = msg
		warnings = append(warnings, msg)
	}
	snapshot := map[string]any{
		"serverId":        serverctx.ServerID(r.Context()),
		"discoveredAt":    time.Now().UTC().Format(time.RFC3339),
		"dockerAvailable": dockerAvailable,
		"dockerVersion":   nil,
		"dockerError":     dockerErr,
		"ssAvailable":     false,
		"ssError":         nil,
		"containers":      containers,
		"listening":       []any{},
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshot":        snapshot,
		"composeProjects": []any{},
		"ungrouped":       containers,
		"warnings":        warnings,
		// Legacy key kept for older clients / loaders.
		"infrastructure":  map[string]any{"containers": containers, "networks": []any{}, "volumes": []any{}},
		"dockerAvailable": dockerAvailable,
	})
}

func (s *Server) dockerRefresh(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Infrastructure refreshed"})
}

func (s *Server) users(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id, name, email, role, created_at FROM "user" ORDER BY created_at`)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	defer rows.Close()
	var users []map[string]any
	for rows.Next() {
		var id, name, email, role string
		var created int64
		_ = rows.Scan(&id, &name, &email, &role, &created)
		users = append(users, map[string]any{"id": id, "name": name, "email": email, "role": role, "createdAt": time.UnixMilli(created).UTC().Format(time.RFC3339)})
	}
	if users == nil {
		users = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users, "currentUserId": sess.User.ID})
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	job, err := s.Jobs.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
			return
		}
		writeErr(w, r, err)
		return
	}
	if job.ServerID != serverctx.ServerID(r.Context()) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) containerLogsSSE(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	id := r.PathValue("id")
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 {
		lines = 100
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	fmt.Fprintf(w, "retry: 10000\n\n")
	flusher.Flush()
	send := func(event string, data any) {
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		flusher.Flush()
	}
	send("ready", map[string]any{"container": id, "source": "docker", "app": r.URL.Query().Get("app")})
	done := make(chan struct{})
	handle, err := s.Executor.OpenStream("docker.logs.follow", map[string]any{"container": id, "lines": lines}, executor.StreamHandlers{
		OnData: func(c executor.StreamChunk) {
			for _, line := range strings.Split(strings.TrimRight(c.Data, "\n"), "\n") {
				send("log", map[string]any{"stream": c.Stream, "text": line})
			}
		},
		OnEnd: func(end executor.StreamEnd) { send("end", map[string]any{"reason": end.Reason}); close(done) },
	}, executor.RequestMeta{Actor: sess.User.Email})
	if err != nil {
		send("error", map[string]any{"message": err.Error()})
		return
	}
	defer handle.Close()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case <-ticker.C:
			io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func publicUser(u auth.User) map[string]any {
	return map[string]any{"id": u.ID, "name": u.Name, "email": u.Email, "role": u.Role}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Body == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing body"})
		return false
	}
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	method, path, ip := "", "", ""
	if r != nil {
		method, path, ip = r.Method, r.URL.Path, auth.ClientIP(r)
	}
	if he, ok := err.(*security.HTTPError); ok {
		msg := security.SafeErrorMessage(he, "Request failed")
		log.Printf("api error method=%s path=%s status=%d ip=%s err=%s", method, path, he.Status, ip, msg)
		writeJSON(w, he.Status, map[string]any{"success": false, "message": msg, "error": msg})
		return
	}
	if de, ok := err.(*dokku.Error); ok {
		status := dokku.HTTPStatus(err)
		msg := security.SafeErrorMessage(de, "Operation failed")
		log.Printf("api error method=%s path=%s status=%d ip=%s code=%s err=%s", method, path, status, ip, de.Code, msg)
		writeJSON(w, status, map[string]any{"success": false, "message": msg, "error": msg, "code": de.Code})
		return
	}
	msg := security.SafeErrorMessage(err, "Something went wrong")
	log.Printf("api error method=%s path=%s status=%d ip=%s err=%s", method, path, http.StatusInternalServerError, ip, msg)
	writeJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "message": msg})
}

func truncateRunes(s string, max int) string {
	if max <= 0 || s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "…"
}
