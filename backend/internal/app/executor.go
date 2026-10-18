package app

import (
	"context"
	"log"

	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
)

// RunExecutor initializes only the privileged socket executor. In particular it
// does not load the web .env, authentication secret, database or SSH credentials.
func RunExecutor(ctx context.Context, cfg executor.SocketConfig) error {
	server, err := executor.StartSocketServer(cfg)
	if err != nil {
		return err
	}
	defer server.Close()
	log.Printf("dokku-panel executor listening on %s", cfg.SocketPath)
	<-ctx.Done()
	return nil
}
