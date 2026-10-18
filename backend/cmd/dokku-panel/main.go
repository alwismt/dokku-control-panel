package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/api"
	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/db"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
)

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "serve" && os.Args[1] != "executor") {
		fmt.Fprintln(os.Stderr, "usage: dokku-panel serve|executor")
		os.Exit(2)
	}
	run := serve
	if os.Args[1] == "executor" {
		run = runExecutor
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func runExecutor() error {
	cfg, err := executor.LoadSocketConfig(os.Getenv)
	if err != nil {
		return err
	}
	server, err := executor.StartSocketServer(cfg)
	if err != nil {
		return err
	}
	defer server.Close()
	log.Printf("dokku-panel executor listening on %s", cfg.SocketPath)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	return nil
}
func serve() error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("the web server must run as an unprivileged user")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	database, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()
	srvAPI := api.New(database, cfg)
	defer srvAPI.Executor.Close()
	if path, err := srvAPI.Auth.EnsureSetupToken(ctx); err != nil {
		return err
	} else if path != "" {
		log.Printf("first-run setup token available at %s", path)
	}
	srv := &http.Server{Addr: cfg.Addr(), Handler: srvAPI.Routes(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() {
		log.Printf("dokku-panel listening on http://%s", cfg.Addr())
		errc <- srv.ListenAndServe()
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errc:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	case <-sig:
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
