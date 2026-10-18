// Package app constructs the web application and owns its resource lifecycle.
package app

import (
	"context"
	"database/sql"
	"log"
	"net"
	"net/http"
	"sync"

	"github.com/alwismt/dokku-control-panel/backend/internal/api"
	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/db"
	"github.com/alwismt/dokku-control-panel/backend/internal/docker"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/service"
)

type App struct {
	Database *sql.DB
	API      *api.Server
	ctx      context.Context
	cancel   context.CancelFunc
	once     sync.Once
	requests sync.WaitGroup
	mu       sync.Mutex
	closing  bool
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	database, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	root, cancel := context.WithCancel(ctx)
	exec := executor.New(cfg)
	authentication := repo.NewAuth(database)
	activity := repo.NewActivity(database)
	servers := service.NewServers(repo.NewServers(database), activity, cfg.BetterAuthSecret)
	exec.ResolveTarget = servers.SSHTarget
	a := &App{Database: database, ctx: root, cancel: cancel}
	a.API = api.New(api.Dependencies{
		Users: authentication, Activity: activity, Config: cfg,
		Auth: auth.New(authentication, activity, cfg), Executor: exec, Docker: docker.New(executor.Adapt(exec)),
		Apps:   service.NewApplications(repo.NewApplications(database), activity, exec),
		Stores: service.NewDatastores(exec), Servers: servers,
		Jobs: service.NewOperationJobs(root, repo.NewJobs(database), activity, exec),
	})
	if path, err := a.API.Auth.EnsureSetupToken(ctx); err != nil {
		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		a.Close(canceled)
		return nil, err
	} else if path != "" {
		log.Printf("first-run setup token available at %s", path)
	}
	return a, nil
}

// BaseContext ensures long-lived HTTP streams can be stopped during shutdown.
func (a *App) BaseContext(net.Listener) context.Context { return a.ctx }
func (a *App) Handler() http.Handler {
	h := a.API.Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		if a.closing {
			a.mu.Unlock()
			http.Error(w, "server shutting down", http.StatusServiceUnavailable)
			return
		}
		a.requests.Add(1)
		a.mu.Unlock()
		defer a.requests.Done()
		ctx, cancel := context.WithCancel(r.Context())
		stop := context.AfterFunc(a.ctx, cancel)
		defer stop()
		defer cancel()
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *App) Close(ctx context.Context) {
	a.once.Do(func() {
		a.mu.Lock()
		a.closing = true
		a.mu.Unlock()
		a.API.Jobs.Shutdown(ctx)
		a.cancel()
		a.requests.Wait()
		a.API.Executor.Close()
		a.Database.Close()
	})
}

// Shutdown drains HTTP and background work against a single shutdown deadline.
func (a *App) Shutdown(ctx context.Context, server *http.Server) error {
	a.API.Jobs.Stop()
	jobsDone := make(chan struct{})
	go func() { a.API.Jobs.Shutdown(ctx); close(jobsDone) }()
	err := server.Shutdown(ctx)
	a.cancel()
	if err != nil {
		_ = server.Close()
	}
	<-jobsDone
	a.Close(ctx)
	return err
}
