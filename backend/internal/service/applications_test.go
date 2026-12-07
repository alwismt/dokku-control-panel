package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
	"github.com/alwismt/dokku-control-panel/backend/internal/testkit"
)

// Only an in-process SSH simulator is used; no real Dokku commands are executed.
func testApplicationSSH(t *testing.T, run func(string, ssh.Channel), connected ...func()) (*Applications, context.Context) {
	t.Helper()
	port := testkit.SSHServer(t, run, connected...)
	exec := executor.New(config.Config{UseFixtures: true})
	exec.ResolveTarget = func(ctx context.Context, id string) (executor.SSHTarget, error) {
		if id != "simulated" {
			t.Errorf("unexpected server %q", id)
		}
		if err := ctx.Err(); err != nil {
			return executor.SSHTarget{}, err
		}
		return executor.SSHTarget{Host: "127.0.0.1", Port: port, Username: "test", Password: "test", DokkuBin: "/fixture/dokku"}, nil
	}
	database := testkit.Database(t)
	t.Cleanup(exec.Close)
	return NewApplications(repo.NewApplications(database), repo.NewActivity(database), exec), serverctx.WithServerID(context.Background(), "simulated")
}

func fixtureCommand(t *testing.T, fixture *executor.FixtureExecutor, command string) executor.ExecResult {
	t.Helper()
	fields := strings.Fields(command)
	if len(fields) < 2 || len(fields) > 3 || fields[0] != "/fixture/dokku" {
		t.Errorf("unexpected command %q", command)
		return executor.ExecResult{}
	}
	op := strings.ReplaceAll(fields[1], ":", ".")
	if op == "ps.scale" {
		op = "ps.scale.show"
	}
	args := map[string]any{}
	if len(fields) == 3 {
		args["app"] = fields[2]
	}
	return fixture.Run(op, args)
}

func writeFixtureResult(ch ssh.Channel, result executor.ExecResult) {
	_, _ = io.WriteString(ch, result.Stdout)
	_, _ = io.WriteString(ch.Stderr(), result.Stderr)
	code := uint32(0)
	if !result.Ok {
		code = 1
	}
	testkit.SSHExit(ch, code)
}

func receiveApplicationTest[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("operation did not reach its synchronization barrier")
	}
	var zero T
	return zero
}

func assertApplicationJSON(t *testing.T, got, want any) {
	t.Helper()
	a, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatalf("response changed:\ngot  %s\nwant %s", a, b)
	}
}

func expectedFixtureApplication(name string) model.Application {
	enabled, count := name != "fresh-app", 1
	domains := []string{}
	switch name {
	case "web-frontend":
		domains = []string{"app.example.com", "www.example.com"}
	case "api-service":
		domains = []string{"api.example.com"}
	}
	deployed := name != "fresh-app"
	status := "running"
	if !deployed {
		status = "not-deployed"
	}
	return model.Application{
		Name: name, Status: status, Deployed: deployed, Running: deployed,
		Domains: domains, Processes: []model.ProcessInfo{}, SSLEnabled: &enabled,
		Report:        &model.ProcessReport{Deployed: deployed, Running: deployed, RestoreOnBoot: true, ProcessCount: &count, Processes: []model.ProcessInfo{}},
		DomainsReport: &model.DomainsReport{AppEnabled: true, GlobalEnabled: true, GlobalDomains: []string{"example.com"}},
		SSL:           &model.SSLInfo{Enabled: enabled, Hostnames: domains},
	}
}

func TestApplicationsParallelReportsAndResponseCompatibility(t *testing.T) {
	for _, detail := range []bool{false, true} {
		t.Run(fmt.Sprintf("detail=%v", detail), func(t *testing.T) {
			fixture := executor.NewFixtureExecutor()
			commands := make(chan string, 10)
			started := make(chan string, 4)
			release := make(chan struct{})
			defer close(release)
			apps, ctx := testApplicationSSH(t, func(command string, ch ssh.Channel) {
				commands <- command
				if !strings.Contains(command, " apps:") {
					started <- command
					<-release
				}
				result := fixtureCommand(t, fixture, command)
				// Preserve parsing of scale emitted on stderr by Dokku.
				if strings.Contains(command, " ps:scale ") {
					result.Stdout, result.Stderr = "", result.Stdout
				}
				writeFixtureResult(ch, result)
			})
			display := "Production"
			metadata := model.AppMetadata{DisplayName: &display, Tags: []string{"prod"}}
			if err := apps.repository.UpsertMetadata(ctx, "web-frontend", metadata, nil); err != nil {
				t.Fatal(err)
			}
			done := make(chan []model.Application, 1)
			go func() {
				if detail {
					app, err := apps.Get(ctx, "web-frontend", &model.Actor{Email: "reader@example.test"})
					if err != nil {
						t.Error(err)
						done <- nil
						return
					}
					done <- []model.Application{*app}
				} else {
					list, err := apps.List(ctx, nil)
					if err != nil {
						t.Error(err)
					}
					done <- list
				}
			}()
			n := 3
			if detail {
				n = 4
			}
			// Every independent report must start before any report can finish.
			for i := 0; i < n; i++ {
				receiveApplicationTest(t, started)
			}
			// Release without racing the deferred cleanup.
			for i := 0; i < n; i++ {
				release <- struct{}{}
			}
			got := receiveApplicationTest(t, done)
			names := []string{"api-service", "fresh-app", "web-frontend"}
			expectedCommands := []string{"/fixture/dokku apps:list", "/fixture/dokku ps:report", "/fixture/dokku domains:report", "/fixture/dokku certs:report"}
			if detail {
				names = []string{"web-frontend"}
				expectedCommands = []string{"/fixture/dokku apps:exists web-frontend", "/fixture/dokku ps:report web-frontend", "/fixture/dokku domains:report web-frontend", "/fixture/dokku certs:report web-frontend", "/fixture/dokku ps:scale web-frontend"}
			}
			want := make([]model.Application, 0, len(names))
			for _, name := range names {
				app := expectedFixtureApplication(name)
				if name == "web-frontend" {
					app.Metadata = &metadata
				}
				if detail {
					app.Processes = []model.ProcessInfo{{Type: "web", Quantity: 2}}
				}
				want = append(want, app)
			}
			assertApplicationJSON(t, got, want)
			var actualCommands []string
			for len(commands) > 0 {
				actualCommands = append(actualCommands, <-commands)
			}
			sort.Strings(actualCommands)
			sort.Strings(expectedCommands)
			if !reflect.DeepEqual(actualCommands, expectedCommands) {
				t.Fatalf("commands %v, want %v", actualCommands, expectedCommands)
			}
		})
	}
}

func TestApplicationsRequiredQueriesAndEmptyList(t *testing.T) {
	for _, tc := range []struct {
		name, output, errorCode string
		detail                  bool
		app                     string
		exit                    uint32
		commandCount            int
	}{
		{name: "empty", output: "=====> My Apps\n", commandCount: 1},
		{name: "list failure", output: "permission denied", errorCode: "FAILED", exit: 1, commandCount: 1},
		{name: "invalid app", detail: true, app: "--bad", errorCode: "VALIDATION"},
		{name: "missing app", detail: true, app: "missing", exit: 1, errorCode: "NOT_FOUND", commandCount: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var commands atomic.Int32
			apps, ctx := testApplicationSSH(t, func(_ string, ch ssh.Channel) {
				commands.Add(1)
				_, _ = io.WriteString(ch.Stderr(), tc.output)
				testkit.SSHExit(ch, tc.exit)
			})
			var err error
			if tc.detail {
				_, err = apps.Get(ctx, tc.app, nil)
			} else {
				var list []model.Application
				list, err = apps.List(ctx, nil)
				if tc.errorCode == "" {
					assertApplicationJSON(t, list, []model.Application{})
				}
			}
			if tc.errorCode != "" {
				var de *dokku.Error
				if !errors.As(err, &de) || de.Code != tc.errorCode {
					t.Fatalf("error %v, want %s", err, tc.errorCode)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if int(commands.Load()) != tc.commandCount {
				t.Fatalf("commands %d, want %d", commands.Load(), tc.commandCount)
			}
		})
	}
	// A resolver failure must retain the existing executor-unavailable error mapping.
	apps := NewApplications(nil, nil, executor.New(config.Config{}))
	defer apps.Exec.Close()
	apps.Exec.ResolveTarget = func(context.Context, string) (executor.SSHTarget, error) {
		return executor.SSHTarget{}, errors.New("simulated unavailable")
	}
	ctx := serverctx.WithServerID(context.Background(), "simulated")
	for _, detail := range []bool{false, true} {
		var err error
		if detail {
			_, err = apps.Get(ctx, "demo", nil)
		} else {
			_, err = apps.List(ctx, nil)
		}
		var de *dokku.Error
		if !errors.As(err, &de) || de.Code != "EXECUTOR_UNAVAILABLE" {
			t.Fatalf("error %v", err)
		}
	}
}

func TestApplicationsListProgressStages(t *testing.T) {
	for _, tc := range []struct {
		name, listOutput string
		want             []string
	}{
		{name: "with apps", listOutput: "api-service\nfresh-app\n", want: []string{"app-list", "reports"}},
		{name: "empty", listOutput: "", want: []string{"app-list"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			apps, ctx := testApplicationSSH(t, func(command string, ch ssh.Channel) {
				if strings.Contains(command, " apps:list") {
					_, _ = io.WriteString(ch, tc.listOutput)
					testkit.SSHExit(ch, 0)
					return
				}
				testkit.SSHExit(ch, 0)
			})
			var got []string
			if _, err := apps.ListWithProgress(ctx, nil, func(stage string) { got = append(got, stage) }); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("progress stages %v, want %v", got, tc.want)
			}
		})
	}
}

func TestApplicationReportPartialFailures(t *testing.T) {
	for _, failed := range [][]string{{"ps.report"}, {"domains.report"}, {"certs.report"}, {"ps.scale.show"}, {"ps.report", "domains.report", "certs.report", "ps.scale.show"}} {
		for _, failure := range []string{"exit", "timeout", "transport"} {
			t.Run(strings.Join(failed, "+")+"/"+failure, func(t *testing.T) {
				fixture := executor.NewFixtureExecutor()
				calls := make(chan string, 4)
				meta := dokku.RequestMeta{RequestID: "request", Actor: "reader@example.test", ServerID: "simulated"}
				run := func(ctx context.Context, op string, args map[string]any, gotMeta dokku.RequestMeta) (dokku.ExecResult, error) {
					calls <- op
					if gotMeta != meta || args["app"] != "web-frontend" {
						t.Errorf("lost scope or actor: %v, %v", args, gotMeta)
					}
					for _, bad := range failed {
						if op == bad {
							switch failure {
							case "timeout":
								return dokku.ExecResult{TimedOut: true}, nil
							case "transport":
								return dokku.ExecResult{}, errors.New("simulated transport failure")
							default:
								return dokku.ExecResult{Stderr: "simulated command failure"}, nil
							}
						}
					}
					result := fixture.Run(op, args)
					return dokku.ExecResult{Ok: result.Ok, Stdout: result.Stdout, Stderr: result.Stderr}, nil
				}
				reports := loadApplicationReports(context.Background(), run, "web-frontend", meta)
				want := expectedFixtureApplication("web-frontend")
				want.Processes = []model.ProcessInfo{{Type: "web", Quantity: 2}}
				for _, bad := range failed {
					switch bad {
					case "ps.report":
						want.Status = "unknown"
						want.Deployed = false
						want.Running = false
						want.Report = nil
					case "domains.report":
						want.Domains = []string{}
						want.DomainsReport = nil
					case "certs.report":
						want.SSLEnabled = nil
						want.SSL = nil
					case "ps.scale.show":
						want.Processes = []model.ProcessInfo{}
					}
				}
				assertApplicationJSON(t, reports.application("web-frontend", nil), want)
				if len(calls) != 4 {
					t.Fatalf("executed %d reports", len(calls))
				}
			})
		}
	}
}

func TestApplicationReportCancellationAndDeadline(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		t.Run(fmt.Sprintf("deadline=%v", deadline), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if deadline {
				// Exercise a request deadline as well as explicit cancellation.
				ctx, cancel = context.WithTimeout(context.Background(), time.Second)
				defer cancel()
			}
			started := make(chan struct{}, 4)
			var finished atomic.Int32
			done := make(chan applicationReports, 1)
			go func() {
				done <- loadApplicationReports(ctx, func(ctx context.Context, _ string, _ map[string]any, _ dokku.RequestMeta) (dokku.ExecResult, error) {
					started <- struct{}{}
					<-ctx.Done()
					finished.Add(1)
					return dokku.ExecResult{TimedOut: ctx.Err() == context.DeadlineExceeded}, ctx.Err()
				}, "demo", dokku.RequestMeta{})
			}()
			for i := 0; i < 4; i++ {
				receiveApplicationTest(t, started)
			}
			if !deadline {
				cancel()
			}
			reports := receiveApplicationTest(t, done)
			if finished.Load() != 4 || reports.scale != nil {
				t.Fatal("returned before all canceled operations finished")
			}
			var calls atomic.Int32
			loadApplicationReports(ctx, func(context.Context, string, map[string]any, dokku.RequestMeta) (dokku.ExecResult, error) {
				calls.Add(1)
				return dokku.ExecResult{}, nil
			}, "demo", dokku.RequestMeta{})
			if calls.Load() != 0 {
				t.Fatal("dispatched reports after cancellation")
			}
		})
	}
}

func TestApplicationsConcurrentRequestsRespectSSHLimit(t *testing.T) {
	fixture := executor.NewFixtureExecutor()
	started := make(chan struct{}, 20)
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	var running, peak, handshakes atomic.Int32
	apps, ctx := testApplicationSSH(t, func(command string, ch ssh.Channel) {
		if !strings.Contains(command, " apps:") {
			n := running.Add(1)
			for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
			}
			started <- struct{}{}
			<-release
			// Stop counting before exit status releases the client-side session slot.
			running.Add(-1)
		}
		writeFixtureResult(ch, fixtureCommand(t, fixture, command))
	}, func() { handshakes.Add(1) })
	done := make(chan error, 3)
	for i := 0; i < 3; i++ {
		go func() { _, err := apps.Get(ctx, "web-frontend", nil); done <- err }()
	}
	for i := 0; i < 6; i++ {
		receiveApplicationTest(t, started)
	}
	if running.Load() != 6 {
		t.Fatalf("expected six occupied sessions, got %d", running.Load())
	}
	unblock()
	for i := 0; i < 3; i++ {
		if err := receiveApplicationTest(t, done); err != nil {
			t.Fatal(err)
		}
	}
	if peak.Load() != 6 || running.Load() != 0 {
		t.Fatalf("peak=%d, running=%d", peak.Load(), running.Load())
	}
	if handshakes.Load() != 1 {
		t.Fatalf("expected one persistent connection, got %d", handshakes.Load())
	}
	if len(started) != 6 {
		t.Fatalf("expected twelve report executions, got %d", len(started)+6)
	}
}

func TestApplicationsCancellationIsolatesOtherSSHSessions(t *testing.T) {
	fixture := executor.NewFixtureExecutor()
	canceledStarted := make(chan struct{}, 4)
	canceledClosed := make(chan struct{}, 4)
	survivorStarted := make(chan struct{}, 16)
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	var handshakes atomic.Int32
	apps, base := testApplicationSSH(t, func(command string, ch ssh.Channel) {
		if !strings.Contains(command, " apps:") {
			if strings.HasSuffix(command, " web-frontend") {
				canceledStarted <- struct{}{}
				// Observe closure of this channel, without terminating the transport.
				_, _ = io.Copy(io.Discard, ch)
				canceledClosed <- struct{}{}
				return
			}
			survivorStarted <- struct{}{}
			<-release
		}
		writeFixtureResult(ch, fixtureCommand(t, fixture, command))
	}, func() { handshakes.Add(1) })
	ctx, cancel := context.WithCancel(base)
	defer cancel()
	canceledDone := make(chan error, 1)
	go func() { _, err := apps.Get(ctx, "web-frontend", nil); canceledDone <- err }()
	for i := 0; i < 4; i++ {
		receiveApplicationTest(t, canceledStarted)
	}
	type response struct {
		app *model.Application
		err error
	}
	survivorDone := make(chan response, 1)
	go func() { app, err := apps.Get(base, "fresh-app", nil); survivorDone <- response{app, err} }()
	receiveApplicationTest(t, survivorStarted)
	cancel()
	// Optional report cancellation retains the established fallback response behavior.
	if err := receiveApplicationTest(t, canceledDone); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		receiveApplicationTest(t, canceledClosed)
	}
	select {
	case <-survivorDone:
		t.Fatal("canceling one request ended the other request")
	default:
	}
	unblock()
	got := receiveApplicationTest(t, survivorDone)
	if got.err != nil {
		t.Fatal(got.err)
	}
	assertApplicationJSON(t, got.app, expectedFixtureApplication("fresh-app"))
	if _, err := apps.List(base, nil); err != nil {
		t.Fatal(err)
	}
	if handshakes.Load() != 1 {
		t.Fatalf("cancellation replaced shared connection: %d handshakes", handshakes.Load())
	}
}

func TestApplicationsCanceledBeforeDispatch(t *testing.T) {
	var calls atomic.Int32
	apps, base := testApplicationSSH(t, func(_ string, ch ssh.Channel) { calls.Add(1); testkit.SSHExit(ch, 0) })
	ctx, cancel := context.WithCancel(base)
	cancel()
	if _, err := apps.List(ctx, nil); err == nil {
		t.Fatal("canceled list succeeded")
	}
	if _, err := apps.Get(ctx, "demo", nil); err == nil {
		t.Fatal("canceled detail succeeded")
	}
	if calls.Load() != 0 {
		t.Fatal("dispatched a canceled request")
	}
}

func TestApplicationsListPartialFailures(t *testing.T) {
	fixture := executor.NewFixtureExecutor()
	apps, ctx := testApplicationSSH(t, func(command string, ch ssh.Channel) {
		switch command {
		case "/fixture/dokku ps:report", "/fixture/dokku domains:report":
			_, _ = io.WriteString(ch.Stderr(), "simulated optional failure")
			testkit.SSHExit(ch, 1)
		default:
			writeFixtureResult(ch, fixtureCommand(t, fixture, command))
		}
	})
	got, err := apps.List(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]model.Application, 0, 3)
	for _, name := range []string{"api-service", "fresh-app", "web-frontend"} {
		app := expectedFixtureApplication(name)
		app.Status = "unknown"
		app.Deployed = false
		app.Running = false
		app.Report = nil
		app.Domains = []string{}
		app.DomainsReport = nil
		want = append(want, app)
	}
	assertApplicationJSON(t, got, want)
}

func TestApplicationReportStateCompatibility(t *testing.T) {
	for _, tc := range []struct {
		deployed, running, enabled bool
		status                     string
	}{
		{true, true, true, "running"}, {true, false, false, "stopped"}, {false, false, false, "not-deployed"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			reports := applicationReports{
				process: map[string]map[string]string{"demo": {"deployed": fmt.Sprint(tc.deployed), "running": fmt.Sprint(tc.running), "restore": "true", "ps restart policy": "on-failure", "processes": "2"}},
				domains: map[string]map[string]string{"demo": {"domains app enabled": "false", "domains global enabled": "false", "domains app vhosts": "-", "domains global vhosts": "-"}},
				certs:   map[string]map[string]string{"demo": {"ssl enabled": fmt.Sprint(tc.enabled), "ssl dir": "-"}},
			}
			app := reports.application("demo", nil)
			if app.Status != tc.status || app.SSLEnabled == nil || *app.SSLEnabled != tc.enabled || app.Report.RestartPolicy == nil || *app.Report.RestartPolicy != "on-failure" || app.Report.ProcessCount == nil || *app.Report.ProcessCount != 2 {
				t.Fatalf("changed state: %#v", app)
			}
			if app.Domains == nil || len(app.Domains) != 0 || app.Processes == nil || app.DomainsReport.GlobalDomains == nil || len(app.DomainsReport.GlobalDomains) != 0 {
				t.Fatal("changed empty-array response shape")
			}
		})
	}
}
