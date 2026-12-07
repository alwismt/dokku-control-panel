package api

import (
	"net/http"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/docker"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/middleware"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
	"github.com/alwismt/dokku-control-panel/backend/internal/webembed"
)

type Dependencies struct {
	Users    *repo.Auth
	Activity *repo.Activity
	Config   config.Config
	Auth     *auth.Service
	Executor *executor.Executor
	Docker   *docker.Client
	Apps     *service.Applications
	Stores   *service.Datastores
	Servers  *service.Servers
	Jobs     *service.OperationJobs
}

// Server receives concrete application dependencies; it creates no infrastructure.
type Server struct {
	Dependencies
	clientErrors *security.RateLimiter
}

func New(deps Dependencies) *Server {
	return &Server{Dependencies: deps, clientErrors: security.NewRateLimiter(30, time.Minute, time.Minute)}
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
	mux.HandleFunc("GET /api/apps/progress", s.withAdmin(s.listAppsProgress))
	mux.HandleFunc("POST /api/apps", s.withAdmin(s.createApp))
	mux.HandleFunc("GET /api/apps/{name}", s.withAdmin(s.getApp))
	mux.HandleFunc("DELETE /api/apps/{name}", s.withAdmin(s.destroyApp))
	mux.HandleFunc("POST /api/apps/{name}/restart", s.withAdmin(s.appAction("restart")))
	mux.HandleFunc("POST /api/apps/{name}/start", s.withAdmin(s.appAction("start")))
	mux.HandleFunc("POST /api/apps/{name}/stop", s.withAdmin(s.appAction("stop")))
	mux.HandleFunc("POST /api/apps/{name}/rebuild", s.withAdmin(s.appAction("rebuild")))
	mux.HandleFunc("GET /api/apps/{name}/overview", s.withAdmin(s.appOverview))
	mux.HandleFunc("GET /api/apps/{name}/overview/progress", s.withAdmin(s.appOverviewProgress))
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
	mux.HandleFunc("GET /api/services/progress", s.withAdmin(s.listServicesProgress))
	mux.HandleFunc("POST /api/services", s.withAdmin(s.provisionService))
	mux.HandleFunc("GET /api/services/{type}/{name}", s.withAdmin(s.getService))
	mux.HandleFunc("DELETE /api/services/{type}/{name}", s.withAdmin(s.destroyService))
	mux.HandleFunc("POST /api/services/{type}/{name}/link", s.withAdmin(s.serviceLink))
	mux.HandleFunc("POST /api/services/{type}/{name}/unlink", s.withAdmin(s.serviceUnlink))
	mux.HandleFunc("POST /api/services/{type}/{name}/start", s.withAdmin(s.serviceAction("start")))
	mux.HandleFunc("POST /api/services/{type}/{name}/stop", s.withAdmin(s.serviceAction("stop")))
	mux.HandleFunc("POST /api/services/{type}/{name}/restart", s.withAdmin(s.serviceAction("restart")))
	mux.HandleFunc("GET /api/services/{type}/{name}/logs", s.withAdmin(s.serviceLogs))
	mux.HandleFunc("GET /api/services/{type}/{name}/logs/stream", s.withAdmin(s.serviceLogsSSE))
	mux.HandleFunc("GET /api/services/{type}/{name}/activity", s.withAdmin(s.serviceActivity))

	mux.HandleFunc("GET /api/servers", s.withAdmin(s.listServers))
	mux.HandleFunc("POST /api/servers", s.withAdmin(s.createServer))
	mux.HandleFunc("DELETE /api/servers/{id}", s.withAdmin(s.deleteServer))
	mux.HandleFunc("POST /api/servers/select", s.withAdmin(s.selectServer))

	mux.HandleFunc("GET /api/docker", s.withAdmin(s.docker))
	mux.HandleFunc("POST /api/docker/refresh", s.withAdmin(s.dockerRefresh))
	mux.HandleFunc("GET /api/users", s.withAdmin(s.users))
	mux.HandleFunc("GET /api/operations/jobs/{id}", s.withAdmin(s.getJob))
	mux.HandleFunc("POST /api/plugins/letsencrypt/install", s.withAdmin(s.installLetsEncrypt))
	mux.HandleFunc("GET /api/containers/logs/{id}", s.withAdmin(s.containerLogsSSE))

	// SPA / static assets
	mux.Handle("/", webembed.Handler())

	return middleware.Security(s.Config, mux)
}

type adminHandler = middleware.AdminHandler

func (s *Server) withAdmin(h adminHandler) http.HandlerFunc {
	return middleware.Admin(s.Auth, s.Servers.ResolveID, h)
}
