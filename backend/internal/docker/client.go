package docker

import (
	"context"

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
		msg := security.SafeErrorMessage(err, "Docker discovery unavailable")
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
