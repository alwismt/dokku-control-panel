package docker

import (
	"context"
	"strings"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

type Client struct{ execute dokku.ExecFunc }

func New(execute dokku.ExecFunc) *Client { return &Client{execute: execute} }

type Discovery struct {
	Containers []any
	Available  bool
	Error      any
	Warnings   []string
}

func (c *Client) Discover(ctx context.Context, meta dokku.RequestMeta) Discovery {
	d := Discovery{Containers: []any{}, Warnings: []string{}}
	out, err := dokku.RunOp(ctx, c.execute, "docker.ps", map[string]any{}, meta)
	if err != nil {
		msg := discoveryError(err)
		d.Error = msg
		d.Warnings = append(d.Warnings, msg)
		return d
	}
	d.Available = true
	for _, container := range ParseDockerPS(out) {
		d.Containers = append(d.Containers, container)
	}
	return d
}

func discoveryError(err error) string {
	message := security.SafeErrorMessage(err, "Docker discovery unavailable")
	lower := strings.ToLower(message)
	switch {
	case strings.Contains(lower, "panel executor"):
		return message
	case strings.Contains(lower, "permission denied"), strings.Contains(lower, "access denied"), strings.Contains(lower, "operation not permitted"):
		return "Docker access was denied for the execution user. " + message
	case strings.Contains(lower, "cannot connect to the docker daemon"), strings.Contains(lower, "is the docker daemon running"), strings.Contains(lower, "error during connect"), strings.Contains(lower, "connection refused"):
		return "Docker daemon is unavailable for the selected context. " + message
	default:
		return message
	}
}
