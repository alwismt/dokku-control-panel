package service

import (
	"context"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
	"golang.org/x/crypto/ssh"
)

func TestLetsEncryptSetupDeduplicatesRetainsServerAndRetriesRenewal(t *testing.T) {
	database := testkit.Database(t)
	var installed, enabled, renewal atomic.Bool
	var installs, renewals, wrongServer atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	port := testkit.SSHServer(t, func(command string, ch ssh.Channel) {
		switch {
		case command == "/fake/dokku plugin:list":
			if installed.Load() {
				state := "disabled"
				if enabled.Load() {
					state = "enabled"
				}
				io.WriteString(ch, "letsencrypt 0.9.4 "+state+" TLS\n")
			}
		case strings.Contains(command, "plugin:install https://github.com/dokku/dokku-letsencrypt.git --name letsencrypt"):
			if installs.Add(1) == 1 {
				close(started)
			}
			<-release
			installed.Store(true)
			enabled.Store(true)
			io.WriteString(ch, "plugin installed\n")
		case strings.Contains(command, "letsencrypt:cron-job --add"):
			if renewals.Add(1) == 1 {
				io.WriteString(ch.Stderr(), "simulated renewal setup failed\n")
				testkit.SSHExit(ch, 1)
				return
			}
			renewal.Store(true)
		default:
			t.Errorf("unexpected command %q", command)
			testkit.SSHExit(ch, 1)
			return
		}
		testkit.SSHExit(ch, 0)
	})
	exec := executor.New(config.Config{})
	exec.ResolveTarget = func(_ context.Context, id string) (executor.SSHTarget, error) {
		if id != "selected-remote" {
			wrongServer.Add(1)
		}
		return executor.SSHTarget{Host: "127.0.0.1", Port: port, Username: "test", Password: "test", DokkuBin: "/fake/dokku"}, nil
	}
	t.Cleanup(exec.Close)
	jobs := NewOperationJobs(context.Background(), repo.NewJobs(database), repo.NewActivity(database), exec)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		jobs.Shutdown(ctx)
	})
	ctx, cancel := context.WithCancel(serverctx.WithServerID(context.Background(), "selected-remote"))
	id, err := jobs.Start(ctx, "plugin.install", "letsencrypt", "letsencrypt", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("installation did not start")
	}
	duplicate, err := jobs.Start(ctx, "plugin.install", "letsencrypt", "letsencrypt", "", nil)
	if err != nil || duplicate != id {
		t.Fatal("duplicate setup was not reused", duplicate, err)
	}
	cancel()
	unblock()
	failed := awaitJob(t, &jobFixture{OperationJobs: jobs}, id)
	if failed.Status != "error" || !strings.Contains(failed.Logs, "simulated renewal setup failed") || !installed.Load() || renewal.Load() || failed.ServerID != "selected-remote" {
		t.Fatalf("partial failure lost: %#v", failed)
	}
	id, err = jobs.Start(serverctx.WithServerID(context.Background(), "selected-remote"), "plugin.install", "letsencrypt", "letsencrypt", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	done := awaitJob(t, &jobFixture{OperationJobs: jobs}, id)
	if done.Status != "success" || installs.Load() != 1 || renewals.Load() != 2 || !renewal.Load() || wrongServer.Load() != 0 || !strings.Contains(done.Logs, "skipping installation") || !strings.Contains(done.SuccessMessage, "automatic renewal") {
		t.Fatalf("retry repeated installation or lost target: %#v", done)
	}
}

func TestLetsEncryptSetupEnablesExistingDisabledPlugin(t *testing.T) {
	database := testkit.Database(t)
	var enabled atomic.Bool
	var enables, renewals atomic.Int32
	port := testkit.SSHServer(t, func(command string, ch ssh.Channel) {
		switch {
		case command == "/fake/dokku plugin:list":
			state := "disabled"
			if enabled.Load() {
				state = "enabled"
			}
			io.WriteString(ch, "letsencrypt 0.9.4 "+state+" TLS\n")
		case strings.Contains(command, "plugin:enable letsencrypt"):
			enables.Add(1)
			enabled.Store(true)
		case strings.Contains(command, "letsencrypt:cron-job --add"):
			if !enabled.Load() {
				t.Error("renewal configured before enabling plugin")
			}
			renewals.Add(1)
		default:
			t.Errorf("unexpected install or certificate issuance: %q", command)
			testkit.SSHExit(ch, 1)
			return
		}
		testkit.SSHExit(ch, 0)
	})
	exec := executor.New(config.Config{})
	exec.ResolveTarget = func(context.Context, string) (executor.SSHTarget, error) {
		return executor.SSHTarget{Host: "127.0.0.1", Port: port, Username: "test", Password: "test", DokkuBin: "/fake/dokku"}, nil
	}
	t.Cleanup(exec.Close)
	jobs := NewOperationJobs(context.Background(), repo.NewJobs(database), repo.NewActivity(database), exec)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		jobs.Shutdown(ctx)
	})
	id, err := jobs.Start(serverctx.WithServerID(context.Background(), "remote"), "plugin.install", "letsencrypt", "letsencrypt", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	job := awaitJob(t, &jobFixture{OperationJobs: jobs}, id)
	if job.Status != "success" || enables.Load() != 1 || renewals.Load() != 1 {
		t.Fatal(job)
	}
}
