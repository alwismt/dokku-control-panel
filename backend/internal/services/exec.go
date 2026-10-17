package services

import (
	"context"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
)

func AdaptExec(e *executor.Executor) dokku.ExecFunc {
	return func(ctx context.Context, op string, args map[string]any, meta dokku.RequestMeta) (dokku.ExecResult, error) {
		res, err := e.Execute(ctx, op, args, executor.RequestMeta{
			RequestID: meta.RequestID, Actor: meta.Actor, ServerID: meta.ServerID,
		})
		if err != nil {
			return dokku.ExecResult{}, err
		}
		return dokku.ExecResult{
			Ok: res.Ok, ExitCode: res.ExitCode, Stdout: res.Stdout, Stderr: res.Stderr,
			TimedOut: res.TimedOut, Truncated: res.Truncated, DurationMs: res.DurationMs,
		}, nil
	}
}
