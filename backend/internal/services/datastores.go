package services

import (
	"context"
	"sort"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

type Datastores struct {
	Exec *executor.Executor
}

type ServiceInfo struct {
	Plugin  string   `json:"plugin"`
	Name    string   `json:"name"`
	Status  *string  `json:"status"`
	Version *string  `json:"version"`
	Links   []string `json:"links"`
}

func (d *Datastores) meta(ctx context.Context, actor *Actor) dokku.RequestMeta {
	email := ""
	if actor != nil {
		email = actor.Email
	}
	return dokku.RequestMeta{Actor: email, ServerID: serverctx.ServerID(ctx), RequestID: security.NewID()}
}

var servicePlugins = []string{"postgres", "redis", "mysql", "mariadb"}

func (d *Datastores) List(ctx context.Context, actor *Actor) ([]ServiceInfo, error) {
	meta := d.meta(ctx, actor)
	var out []ServiceInfo
	for _, plugin := range servicePlugins {
		stdout, err := dokku.RunOp(ctx, AdaptExec(d.Exec), "service.list", map[string]any{"plugin": plugin}, meta)
		if err != nil {
			if de, ok := err.(*dokku.Error); ok && de.Code == "PLUGIN_MISSING" {
				continue
			}
			// treat as empty for that plugin
			continue
		}
		for _, name := range dokku.ParseNameList(stdout) {
			out = append(out, ServiceInfo{Plugin: plugin, Name: name, Links: []string{}})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Plugin == out[j].Plugin {
			return out[i].Name < out[j].Name
		}
		return out[i].Plugin < out[j].Plugin
	})
	return out, nil
}

func (d *Datastores) Get(ctx context.Context, plugin, name string, actor *Actor) (*ServiceInfo, error) {
	if err := dokku.ValidatePlugin(plugin); err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	meta := d.meta(ctx, actor)
	stdout, err := dokku.RunOp(ctx, AdaptExec(d.Exec), "service.info", map[string]any{"plugin": plugin, "name": name}, meta)
	if err != nil {
		return nil, err
	}
	kv := dokku.ParseKeyValues(stdout)
	info := &ServiceInfo{Plugin: plugin, Name: name, Links: dokku.ParseWords(kv["links"])}
	if v := kv["status"]; v != "" {
		info.Status = &v
	}
	if v := kv["version"]; v != "" {
		info.Version = &v
	}
	if info.Links == nil {
		info.Links = []string{}
	}
	return info, nil
}

func (d *Datastores) Link(ctx context.Context, plugin, name, app string, actor *Actor) error {
	_, err := dokku.RunOp(ctx, AdaptExec(d.Exec), "service.link", map[string]any{"plugin": plugin, "name": name, "app": app}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Unlink(ctx context.Context, plugin, name, app string, actor *Actor) error {
	_, err := dokku.RunOp(ctx, AdaptExec(d.Exec), "service.unlink", map[string]any{"plugin": plugin, "name": name, "app": app}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Start(ctx context.Context, plugin, name string, actor *Actor) error {
	_, err := dokku.RunOp(ctx, AdaptExec(d.Exec), "service.start", map[string]any{"plugin": plugin, "name": name}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Stop(ctx context.Context, plugin, name string, actor *Actor) error {
	_, err := dokku.RunOp(ctx, AdaptExec(d.Exec), "service.stop", map[string]any{"plugin": plugin, "name": name}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Restart(ctx context.Context, plugin, name string, actor *Actor) error {
	_, err := dokku.RunOp(ctx, AdaptExec(d.Exec), "service.restart", map[string]any{"plugin": plugin, "name": name}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Logs(ctx context.Context, plugin, name string, lines int, actor *Actor) (string, error) {
	if lines <= 0 {
		lines = 100
	}
	return dokku.RunOp(ctx, AdaptExec(d.Exec), "service.logs", map[string]any{"plugin": plugin, "name": name, "lines": lines}, d.meta(ctx, actor))
}
