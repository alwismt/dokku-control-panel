package executor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sshtransport "github.com/alwismt/dokku-control-panel/backend/internal/ssh"
)

func TestPluginInstallAllowlistAndPrivileges(t *testing.T) {
	built, err := BuildOperation("plugin.install", map[string]any{"plugin": "letsencrypt"})
	if err != nil || !built.Spec.Privileged || strings.Join(built.Argv, " ") != "plugin:install https://github.com/dokku/dokku-letsencrypt.git --name letsencrypt" {
		t.Fatal(built, err)
	}
	for _, args := range []map[string]any{{"plugin": "letsencrypt", "url": "https://untrusted.test"}, {"plugin": "unknown"}} {
		if _, err := BuildOperation("plugin.install", args); err == nil {
			t.Fatal("untrusted plugin accepted")
		}
	}
	if _, err := BuildOperation("service.list", map[string]any{"plugin": "letsencrypt"}); err == nil {
		t.Fatal("TLS plugin accepted as a datastore")
	}
	if _, err := remoteOperationCommand(SSHTarget{DokkuBin: "/usr/bin/dokku"}, sshtransport.DokkuMode, built); err == nil {
		t.Fatal("privileged operation allowed over restricted Dokku SSH")
	}
	for _, op := range []string{"plugin.enable", "letsencrypt.renewal.add"} {
		if !Operations[op].Privileged {
			t.Fatal("missing privilege marker", op)
		}
	}
}

func TestRemotePluginSetupRootSudoAndDeniedSudo(t *testing.T) {
	for _, scenario := range []string{"root", "sudo", "denied"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, script string) string {
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700); err != nil {
					t.Fatal(err)
				}
				return path
			}
			uid := "1000"
			if scenario == "root" {
				uid = "0"
			}
			write("id", "printf '%s' '"+uid+"'\n")
			write("sudo", "[ \"$1\" = -n ] && [ \"$2\" = -- ] || exit 9\n"+func() string {
				if scenario == "denied" {
					return "printf '%s\\n' 'sudo: a password is required' >&2\nexit 1\n"
				}
				return "shift 2\nprintf '%s\\n' 'used-sudo'\nexec \"$@\"\n"
			}())
			binary := write("dokku", "printf '%s\\n' 'executed-plugin-command'\nprintf '%s\\n' \"$@\"\n")
			built, err := BuildOperation("plugin.install", map[string]any{"plugin": "letsencrypt"})
			if err != nil {
				t.Fatal(err)
			}
			command, err := remoteOperationCommand(SSHTarget{DokkuBin: binary}, sshtransport.ShellMode, built)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("/bin/sh", "-c", command)
			cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
			out, err := cmd.CombinedOutput()
			if scenario == "denied" {
				if err == nil || strings.Contains(string(out), "executed-plugin-command") || !strings.Contains(string(out), "password is required") {
					t.Fatal("denied sudo dispatched operation", string(out), err)
				}
				return
			}
			if err != nil || strings.Count(string(out), "executed-plugin-command") != 1 || strings.Contains(string(out), "used-sudo") != (scenario == "sudo") || !strings.Contains(string(out), letsencryptRepo) {
				t.Fatal("incorrect privileged command", string(out), err)
			}
		})
	}
}

func TestLocalPluginSetupRequiresRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("non-root execution guard requires a non-root test process")
	}
	runner := NewRunner("/does/not/exist")
	result := runner.RunContext(context.Background(), RunSpec{Privileged: true, Argv: []string{"letsencrypt:cron-job", "--add"}, Timeout: time.Second, MaxBuffer: 1024})
	if result.Ok || !strings.Contains(result.Stderr, "requires root access") {
		t.Fatal(result)
	}
	var end StreamEnd
	h := runner.Stream(StreamSpec{Privileged: true, Argv: []string{"plugin:install"}, Timeout: time.Second}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(e StreamEnd) { end = e }})
	h.Close()
	if end.Reason != "error" || !strings.Contains(end.Error, "root") {
		t.Fatal(end)
	}
}
