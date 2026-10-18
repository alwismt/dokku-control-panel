package service

import (
	"context"
	"sort"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

type Datastores struct {
	Exec *executor.Executor
}

func (d *Datastores) meta(ctx context.Context, actor *model.Actor) dokku.RequestMeta {
	email := ""
	if actor != nil {
		email = actor.Email
	}
	return dokku.RequestMeta{Actor: email, ServerID: serverctx.ServerID(ctx), RequestID: security.NewID()}
}

var servicePlugins = []string{"postgres", "redis", "mysql", "mariadb"}

func (d *Datastores) List(ctx context.Context, actor *model.Actor) ([]model.ServiceInfo, error) {
	meta := d.meta(ctx, actor)
	out := []model.ServiceInfo{}
	for _, plugin := range servicePlugins {
		stdout, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.list", map[string]any{"plugin": plugin}, meta)
		if err != nil {
			if de, ok := err.(*dokku.Error); ok && de.Code == "PLUGIN_MISSING" {
				continue
			}
			return nil, err
		}
		for _, name := range dokku.ParseNameList(stdout) {
			out = append(out, model.ServiceInfo{Plugin: plugin, Name: name, Links: []string{}})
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

func (d *Datastores) Get(ctx context.Context, plugin, name string, actor *model.Actor) (*model.ServiceInfo, error) {
	if err := dokku.ValidatePlugin(plugin); err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	meta := d.meta(ctx, actor)
	stdout, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.info", map[string]any{"plugin": plugin, "name": name}, meta)
	if err != nil {
		return nil, err
	}
	kv := dokku.ParseKeyValues(stdout)
	info := &model.ServiceInfo{Plugin: plugin, Name: name, Links: dokku.ParseWords(kv["links"])}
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

func (d *Datastores) Link(ctx context.Context, plugin, name, app string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.link", map[string]any{"plugin": plugin, "name": name, "app": app}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Unlink(ctx context.Context, plugin, name, app string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.unlink", map[string]any{"plugin": plugin, "name": name, "app": app}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Start(ctx context.Context, plugin, name string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.start", map[string]any{"plugin": plugin, "name": name}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Stop(ctx context.Context, plugin, name string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.stop", map[string]any{"plugin": plugin, "name": name}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Restart(ctx context.Context, plugin, name string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.restart", map[string]any{"plugin": plugin, "name": name}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Logs(ctx context.Context, plugin, name string, lines int, actor *model.Actor) (string, error) {
	if lines <= 0 {
		lines = 100
	}
	return dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.logs", map[string]any{"plugin": plugin, "name": name, "lines": lines}, d.meta(ctx, actor))
}

func NewDatastores(exec *executor.Executor) *Datastores { return &Datastores{Exec: exec} }
