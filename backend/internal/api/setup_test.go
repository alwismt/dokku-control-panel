package api

import (
	"context"
	"database/sql"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/docker"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
)

func newTestServer(database *sql.DB, cfg config.Config) *Server {
	exec := executor.New(cfg)
	servers := service.NewServers(repo.NewServers(database), repo.NewActivity(database), cfg.BetterAuthSecret)
	exec.ResolveTarget = servers.SSHTarget
	return New(Dependencies{Users: repo.NewAuth(database), Activity: repo.NewActivity(database), Config: cfg, Auth: auth.New(repo.NewAuth(database), repo.NewActivity(database), cfg), Executor: exec, Docker: docker.New(executor.Adapt(exec)),
		Apps: service.NewApplications(repo.NewApplications(database), repo.NewActivity(database), exec), Stores: service.NewDatastores(exec),
		Servers: servers, Jobs: service.NewOperationJobs(context.Background(), repo.NewJobs(database), repo.NewActivity(database), exec)})
}
