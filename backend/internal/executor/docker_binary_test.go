package executor

import (
	"context"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeDockerCLI(t *testing.T, path, script string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
}

func clearDockerEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG", "DOCKER_TLS", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH", "DOCKER_API_VERSION"} {
		old, present := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if present {
				os.Setenv(key, old)
			} else {
				os.Unsetenv(key)
			}
		})
	}
}

func TestDockerBinarySearchLocations(t *testing.T) {
	for _, tc := range []struct {
		goos     string
		standard []string
	}{
		{"linux", []string{"/usr/bin/docker", "/usr/local/bin/docker", "/bin/docker", "/test-home/bin/docker", "/test-home/.local/bin/docker"}},
		{"darwin", []string{"/test-home/.docker/bin/docker", "/opt/homebrew/bin/docker", "/usr/local/bin/docker", "/Applications/Docker.app/Contents/Resources/bin/docker", "/test-home/Applications/Docker.app/Contents/Resources/bin/docker"}},
	} {
		t.Run(tc.goos, func(t *testing.T) {
			paths := dockerBinaryPaths(tc.goos, "/test-home", "/custom/bin:/another/bin:.:relative:")
			want := append([]string{"/custom/bin/docker", "/another/bin/docker"}, tc.standard...)
			if !reflect.DeepEqual(paths, want) {
				t.Fatalf("paths %#v want %#v", paths, want)
			}
			for i, path := range paths {
				t.Run(path, func(t *testing.T) {
					root := t.TempDir()
					isolated := make([]string, len(paths))
					for n, candidate := range paths {
						isolated[n] = filepath.Join(root, strings.TrimPrefix(candidate, "/"))
					}
					writeDockerCLI(t, isolated[i], "echo found\n")
					got, err := findDockerBinary(isolated)
					if err != nil || got != isolated[i] {
						t.Fatalf("%q %v", got, err)
					}
				})
			}
		})
	}
}

func TestDockerBinarySkipsInvalidFilesAndPrefersPATH(t *testing.T) {
	dir := t.TempDir()
	broken, nonExecutable, directory, first, second := filepath.Join(dir, "broken"), filepath.Join(dir, "no-exec"), filepath.Join(dir, "directory"), filepath.Join(dir, "first"), filepath.Join(dir, "second")
	if err := os.Symlink(filepath.Join(dir, "missing"), broken); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nonExecutable, []byte("no execute bit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	writeDockerCLI(t, first, "echo first\n")
	writeDockerCLI(t, second, "echo second\n")
	got, err := findDockerBinary([]string{broken, nonExecutable, directory, first, second})
	if err != nil || got != first {
		t.Fatalf("%q %v", got, err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(first, link); err != nil {
		t.Fatal(err)
	}
	if got, err := findDockerBinary([]string{link}); err != nil || got != link {
		t.Fatalf("valid symlink: %q %v", got, err)
	}
	if _, err := findDockerBinary([]string{broken, nonExecutable, directory}); err != errDockerNotFound {
		t.Fatal(err)
	}
}

func TestDockerWithoutEnvironmentUsesSavedContextAndCurrentHome(t *testing.T) {
	clearDockerEnvironment(t)
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PATH", filepath.Join(dir, "empty-path"))
	t.Setenv("BETTER_AUTH_SECRET", "must-not-inherit")
	t.Setenv("UNRELATED_SETTING", "must-not-inherit")
	config := filepath.Join(dir, ".docker/config.json")
	if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("{\"currentContext\":\"desktop-linux\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "Applications/Docker.app/Contents/Resources/bin/docker")
	writeDockerCLI(t, binary, `IFS= read -r selected < "$HOME/.docker/config.json"
printf '%s\n' "$1" "$selected" "${DOCKER_HOST-unset}" "${DOCKER_CONTEXT-unset}" "${DOCKER_CONFIG-unset}" "${BETTER_AUTH_SECRET-clean}" "${UNRELATED_SETTING-clean}"
`)
	r := NewRunner("/missing/dokku")
	// Inject the OS-specific candidate list so both platforms are exercised on any host.
	r.DockerBin = ""
	r.dockerPaths = nil
	for _, candidate := range dockerBinaryPaths("darwin", dir, filepath.Join(dir, "empty-path")) {
		if strings.HasPrefix(candidate, dir+string(filepath.Separator)) {
			r.dockerPaths = append(r.dockerPaths, candidate)
		}
	}
	result := r.RunContext(context.Background(), RunSpec{Binary: BinaryDocker, Argv: []string{"ps"}, Timeout: time.Second, MaxBuffer: 4096})
	if !result.Ok || result.Stdout != "ps\n{\"currentContext\":\"desktop-linux\"}\nunset\nunset\nunset\nclean\nclean\n" {
		t.Fatalf("%#v", result)
	}
	// The runner never pins or changes the daemon context; Docker rereads its saved choice.
	if err := os.WriteFile(config, []byte("{\"currentContext\":\"colima\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	result = r.Run(RunSpec{Binary: BinaryDocker, Argv: []string{"inspect"}, Timeout: time.Second, MaxBuffer: 4096})
	if !result.Ok || !strings.Contains(result.Stdout, "inspect\n{\"currentContext\":\"colima\"}\n") {
		t.Fatal(result)
	}
}

func TestDockerRetriesDiscoveryAndUsesItForSnapshotsAndStreams(t *testing.T) {
	clearDockerEnvironment(t)
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	binary := filepath.Join(dir, "docker")
	r := NewRunner("/missing/dokku")
	r.DockerBin = ""
	r.dockerPaths = []string{binary}
	result := r.Run(RunSpec{Binary: BinaryDocker, Timeout: time.Second, MaxBuffer: 4096})
	if result.Ok || result.Stderr != errDockerNotFound.Error() {
		t.Fatal(result)
	}
	end := make(chan StreamEnd, 1)
	handle := r.Stream(StreamSpec{Binary: BinaryDocker, Timeout: time.Second}, StreamHandlers{OnData: func(StreamChunk) {}, OnEnd: func(e StreamEnd) { end <- e }})
	select {
	case e := <-end:
		if e.Reason != "error" || e.Error != errDockerNotFound.Error() {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing end")
	}
	handle.Close()
	writeDockerCLI(t, binary, `printf '%s\n' "$*"`)
	result = r.Run(RunSpec{Binary: BinaryDocker, Argv: []string{"logs", "--tail", "200", "abc123"}, Timeout: time.Second, MaxBuffer: 4096})
	if !result.Ok || result.Stdout != "logs --tail 200 abc123\n" {
		t.Fatal(result)
	}
	var output strings.Builder
	handle = r.Stream(StreamSpec{Binary: BinaryDocker, Argv: []string{"logs", "-f", "--tail", "200", "abc123"}, Timeout: time.Second}, StreamHandlers{OnData: func(c StreamChunk) { output.WriteString(c.Data) }, OnEnd: func(e StreamEnd) { end <- e }})
	select {
	case e := <-end:
		if e.Reason != "exit" || output.String() != "logs -f --tail 200 abc123\n" {
			t.Fatal(e, output.String())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stream stuck")
	}
	handle.Close()
	// Once an installation disappears, rediscover without touching shared runner state.
	r.DockerBin = binary
	if err := os.Remove(binary); err != nil {
		t.Fatal(err)
	}
	fallback := filepath.Join(dir, "fallback/docker")
	r.dockerPaths = append(r.dockerPaths, fallback)
	writeDockerCLI(t, fallback, "echo fallback\n")
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			out := r.Run(RunSpec{Binary: BinaryDocker, Timeout: time.Second, MaxBuffer: 4096})
			if !out.Ok || out.Stdout != "fallback\n" {
				t.Errorf("%#v", out)
			}
		}()
	}
	group.Wait()
}

func TestRunnerUsesUserHomeWhenHOMEIsAbsent(t *testing.T) {
	current, err := user.Current()
	if err != nil {
		t.Skip(err)
	}
	t.Setenv("HOME", "")
	env := minimalEnv()
	if !strings.Contains(strings.Join(env, "\n"), "HOME="+current.HomeDir+"\n") {
		t.Fatal("did not restore the execution user's home")
	}
}

func TestDockerDoesNotSwitchRuntimesWhenCurrentContextFails(t *testing.T) {
	clearDockerEnvironment(t)
	dir := t.TempDir()
	first, other := filepath.Join(dir, "preferred/docker"), filepath.Join(dir, "other/docker")
	writeDockerCLI(t, first, "echo 'Cannot connect to the Docker daemon for current context' >&2\nexit 1\n")
	writeDockerCLI(t, other, "echo wrong-runtime\n")
	runner := NewRunner("/missing/dokku")
	runner.DockerBin = ""
	runner.dockerPaths = []string{first, other}
	result := runner.Run(RunSpec{Binary: BinaryDocker, Argv: []string{"ps"}, Timeout: time.Second, MaxBuffer: 4096})
	if result.Ok || result.Stdout != "" || !strings.Contains(result.Stderr, "current context") {
		t.Fatalf("unexpected runtime fallback: %#v", result)
	}
}
