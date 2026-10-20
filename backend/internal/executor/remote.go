package executor

import (
	"context"
	"strings"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	sshtransport "github.com/alwismt/dokku-control-panel/backend/internal/ssh"
)

func remoteBinary(target SSHTarget, binary Binary) string {
	switch binary {
	case BinaryDocker:
		return "/usr/bin/docker"
	case BinarySS:
		return "/usr/bin/ss"
	default:
		return target.DokkuBin
	}
}

func ShellEscape(arg string) string {
	if arg == "" {
		return "''"
	}
	if regexpSafe(arg) {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
}
func regexpSafe(s string) bool {
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("_./:=@%+,-", r)) {
			return false
		}
	}
	return true
}
func BuildRemoteCommand(bin string, argv []string) string {
	parts := make([]string, 0, len(argv)+1)
	if bin != "" {
		parts = append(parts, bin)
	}
	parts = append(parts, argv...)
	for i, p := range parts {
		parts[i] = ShellEscape(p)
	}
	return strings.Join(parts, " ")
}

func shellRequired() error {
	return &dokku.Error{Code: "SSH_SHELL_REQUIRED", Message: "This connection supports Dokku commands only. Connect with an SSH account that provides shell access to use host metrics and direct Docker tools."}
}

func remoteCommand(target SSHTarget, mode sshtransport.CommandMode, binary Binary, argv []string) (string, error) {
	if mode == sshtransport.DokkuMode {
		if binary != BinaryDokku {
			return "", shellRequired()
		}
		return BuildRemoteCommand("", argv), nil
	}
	return BuildRemoteCommand(remoteBinary(target, binary), argv), nil
}

func remoteOperationCommand(target SSHTarget, mode sshtransport.CommandMode, built BuiltOperation) (string, error) {
	if !built.Spec.Privileged {
		return remoteCommand(target, mode, built.Binary, built.Argv)
	}
	if mode != sshtransport.ShellMode {
		return "", &dokku.Error{Code: "SSH_SHELL_REQUIRED", Message: "Plugin setup requires a shell SSH connection with root access or passwordless sudo. Select a suitable server connection or install the plugin manually."}
	}
	command := BuildRemoteCommand(target.DokkuBin, built.Argv)
	// Choose privileges before dispatch. Never try the mutating operation twice.
	script := `if [ "$(id -u)" = 0 ]; then exec ` + command + `; fi
if ! command -v sudo >/dev/null 2>&1; then printf '%s\n' 'Plugin setup requires root access or passwordless sudo.' >&2; exit 1; fi
exec sudo -n -- ` + command
	return BuildRemoteCommand("/bin/sh", []string{"-c", script}), nil
}

func (e *Executor) SSHCommandMode(ctx context.Context, id string) (sshtransport.CommandMode, error) {
	target, err := e.Target(ctx, id)
	if err != nil {
		return "", err
	}
	return e.SSH.CommandMode(ctx, id, transportTarget(target))
}

func (e *Executor) RequireShell(ctx context.Context, id string) error {
	if e.Mode(id) != "ssh" {
		return nil
	}
	mode, err := e.SSHCommandMode(ctx, id)
	if err != nil {
		return dokku.ExecutorError(err)
	}
	if mode != sshtransport.ShellMode {
		return shellRequired()
	}
	return nil
}

func transportTarget(t SSHTarget) sshtransport.Target {
	return sshtransport.Target{Host: t.Host, Port: t.Port, Username: t.Username, Password: t.Password, PrivateKey: t.PrivateKey, Passphrase: t.Passphrase, Identity: t.DokkuBin, DetectCommandMode: true}
}
func transportHandlers(h StreamHandlers) sshtransport.StreamHandlers {
	return sshtransport.StreamHandlers{
		OnData: func(c sshtransport.StreamChunk) { h.OnData(StreamChunk(c)) },
		OnEnd:  func(e sshtransport.StreamEnd) { h.OnEnd(StreamEnd(e)) },
	}
}
