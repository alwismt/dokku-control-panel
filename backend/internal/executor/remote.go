package executor

import (
	"strings"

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
	parts := append([]string{bin}, argv...)
	for i, p := range parts {
		parts[i] = ShellEscape(p)
	}
	return strings.Join(parts, " ")
}

func transportTarget(t SSHTarget) sshtransport.Target {
	return sshtransport.Target{Host: t.Host, Port: t.Port, Username: t.Username, Password: t.Password, PrivateKey: t.PrivateKey, Identity: t.DokkuBin}
}
func transportHandlers(h StreamHandlers) sshtransport.StreamHandlers {
	return sshtransport.StreamHandlers{
		OnData: func(c sshtransport.StreamChunk) { h.OnData(StreamChunk(c)) },
		OnEnd:  func(e sshtransport.StreamEnd) { h.OnEnd(StreamEnd(e)) },
	}
}
