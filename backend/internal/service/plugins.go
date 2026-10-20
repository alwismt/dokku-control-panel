package service

import (
	"context"
	"fmt"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
)

func (o *OperationJobs) setupLetsEncrypt(ctx context.Context, id string, meta executor.RequestMeta, appendLog func(string), stream func(string, string, map[string]any) error) error {
	pluginState := func() (installed, enabled bool, err error) {
		out, err := dokku.RunOp(ctx, executor.Adapt(o.Exec), "plugin.list", nil, dokku.RequestMeta{ServerID: meta.ServerID, Actor: meta.Actor, RequestID: meta.RequestID})
		if err != nil {
			return false, false, err
		}
		for _, p := range dokku.ParsePluginList(out) {
			if p.Name == "letsencrypt" {
				return true, p.Enabled, nil
			}
		}
		return false, false, nil
	}
	run := func(op, phase string, args map[string]any) error {
		o.set(ctx, id, "running", phase, "", nil)
		res, err := o.Exec.Execute(ctx, op, args, meta)
		appendLog(res.Stdout + res.Stderr)
		if err != nil {
			return err
		}
		if !res.Ok {
			return dokku.FailureToError(op, dokku.ExecResult(res))
		}
		return nil
	}
	o.set(ctx, id, "running", "checking_plugin", "", nil)
	installed, enabled, err := pluginState()
	if err != nil {
		return err
	}
	args := map[string]any{"plugin": "letsencrypt"}
	if !installed {
		if err := stream("plugin.install", "installing_plugin", args); err != nil {
			return err
		}
		installed, enabled, err = pluginState()
		if err != nil {
			return err
		}
		if !installed {
			return fmt.Errorf("Installation finished but Let's Encrypt was not found. Check the setup logs before retrying")
		}
	} else {
		appendLog("Let's Encrypt is already installed; skipping installation.\n")
	}
	if !enabled {
		if err := run("plugin.enable", "enabling_plugin", args); err != nil {
			return err
		}
	}
	if err := run("letsencrypt.renewal.add", "configuring_renewal", nil); err != nil {
		return err
	}
	o.set(ctx, id, "running", "verifying_plugin", "", nil)
	_, enabled, err = pluginState()
	if err != nil {
		return err
	}
	if !enabled {
		return fmt.Errorf("Let's Encrypt is not enabled after setup. Check the setup logs before retrying")
	}
	appendLog("Let's Encrypt is enabled and the automatic renewal command completed successfully. Certificates must be requested separately.\n")
	return nil
}
