package executor

import (
	"errors"
	"net"
	"os"
	"sync"
	"syscall"
)

var bindMu sync.Mutex

func listenRestricted(path string) (*net.UnixListener, error) {
	bindMu.Lock()
	defer bindMu.Unlock()
	old := syscall.Umask(0077)
	defer syscall.Umask(old)
	return net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
}

func isRefused(err error) bool { return errors.Is(err, syscall.ECONNREFUSED) }

func openAuditFile(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_APPEND|syscall.O_CREAT|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0640)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("audit log must be a regular file")
	}
	if err == nil {
		err = f.Chmod(0640)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
