package ssh

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const ShellProbeCommand = "/bin/sh -c 'printf %s dokku-control-panel-shell-probe'"
const shellProbeMarker = "dokku-control-panel-shell-probe"

var dokkuVersionResponse = regexp.MustCompile(`(?m)^\s*dokku version\s+\d+\.\d+\.\d+(?:[-+.][0-9A-Za-z.-]+)?\s*$`)

func detectCommandMode(ctx context.Context, client *ssh.Client, timeout time.Duration) (CommandMode, error) {
	out, err := detectionProbe(ctx, client, ShellProbeCommand, timeout)
	if err == nil && strings.TrimSpace(out) == shellProbeMarker {
		return ShellMode, nil
	}
	var exited *ssh.ExitError
	if err != nil && !errors.As(err, &exited) {
		return "", fmt.Errorf("SSH command detection failed: %w", err)
	}
	out, err = detectionProbe(ctx, client, "version", timeout)
	if err != nil {
		return "", fmt.Errorf("SSH command detection failed: neither shell nor Dokku command access was confirmed")
	}
	if !dokkuVersionResponse.MatchString(out) {
		return "", fmt.Errorf("SSH command detection failed: unrecognized Dokku version response")
	}
	return DokkuMode, nil
}

func detectionProbe(parent context.Context, client *ssh.Client, command string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	// Closing the unpublished connection also bounds a stalled NewSession call.
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	out := limitBuffer{max: 16 * 1024, onLimit: cancel}
	errout := limitBuffer{max: 16 * 1024, onLimit: cancel}
	session.Stdout, session.Stderr = &out, &errout
	err = session.Run(command)
	if out.truncated || errout.truncated {
		return "", fmt.Errorf("SSH detection output exceeded the size limit")
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return out.String(), err
}

func (m *SSHManager) CommandMode(ctx context.Context, id string, target Target) (CommandMode, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	entry, err := m.entry(id, target)
	if err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-entry.ready:
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if entry.err != nil {
		return "", entry.err
	}
	if err := entry.ctx.Err(); err != nil {
		return "", fmt.Errorf("SSH connection closed")
	}
	return entry.mode, nil
}
