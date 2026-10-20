package executor

import (
	"errors"
	"os"
	"path/filepath"
)

var errDockerNotFound = errors.New("Docker CLI was not found on this machine. Install Docker to enable container discovery.")

// dockerBinaryPaths uses only the execution user's startup environment and known
// installation locations. Requests cannot supply an executable or search path.
func dockerBinaryPaths(goos, home, searchPath string) []string {
	paths := []string{}
	for _, dir := range filepath.SplitList(searchPath) {
		// Match Go's protection against accidentally executing a binary from the cwd.
		if filepath.IsAbs(dir) {
			paths = append(paths, filepath.Join(dir, "docker"))
		}
	}
	switch goos {
	case "linux":
		paths = append(paths, "/usr/bin/docker", "/usr/local/bin/docker", "/bin/docker",
			filepath.Join(home, "bin/docker"), filepath.Join(home, ".local/bin/docker"))
	case "darwin":
		paths = append(paths, filepath.Join(home, ".docker/bin/docker"), "/opt/homebrew/bin/docker", "/usr/local/bin/docker",
			"/Applications/Docker.app/Contents/Resources/bin/docker", filepath.Join(home, "Applications/Docker.app/Contents/Resources/bin/docker"))
	}
	seen := map[string]bool{}
	unique := make([]string, 0, len(paths))
	for _, path := range paths {
		if filepath.IsAbs(path) && !seen[path] {
			unique = append(unique, path)
			seen[path] = true
		}
	}
	return unique
}

func executableFile(path string) bool {
	info, err := os.Stat(path) // Follow symlinks, rejecting missing targets.
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}

func findDockerBinary(paths []string) (string, error) {
	for _, path := range paths {
		if executableFile(path) {
			return path, nil
		}
	}
	return "", errDockerNotFound
}
