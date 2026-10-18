package service

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/config"
	"github.com/alwismt/dokku-control-panel/backend/internal/db"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

type jobFixture struct {
	*OperationJobs
	database *sql.DB
}

func testJobs(t *testing.T, script string) *jobFixture {
	t.Helper()
	database, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	bin := filepath.Join(t.TempDir(), "dokku")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	jobs := NewOperationJobs(context.Background(), repo.NewJobs(database), repo.NewActivity(database), executor.New(config.Config{DokkuBin: bin}))
	t.Cleanup(func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		jobs.Shutdown(ctx)
		jobs.Exec.Close()
	})
	return &jobFixture{OperationJobs: jobs, database: database}
}
func awaitJob(t *testing.T, jobs *jobFixture, id string) *model.OperationJob {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		j, err := jobs.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if (j.Status == "success" || j.Status == "error") && !j.Live {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job never finished")
	return nil
}
func TestJobsWaitForActualExitAndFinalOutput(t *testing.T) {
	for _, code := range []int{0, 7} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			jobs := testJobs(t, fmt.Sprintf("echo starting\nsleep 0.4\necho final-output >&2\nexit %d\n", code))
			id, err := jobs.Start(context.Background(), "app.create", "", "demo", "/apps/demo", nil)
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(250 * time.Millisecond)
			j, err := jobs.Get(context.Background(), id)
			if err != nil || j.Status != "running" {
				t.Fatalf("premature completion %#v %v", j, err)
			}
			j = awaitJob(t, jobs, id)
			want := "success"
			if code != 0 {
				want = "error"
			}
			if j.Status != want || !strings.Contains(j.Logs, "final-output") || j.FinishedAt == nil {
				t.Fatalf("bad result %#v", j)
			}
		})
	}
}
func TestJobRetainsSelectedServer(t *testing.T) {
	jobs := testJobs(t, "exit 0")
	selected := make(chan string, 1)
	jobs.Exec.ResolveTarget = func(_ context.Context, id string) (executor.SSHTarget, error) {
		selected <- id
		return executor.SSHTarget{}, fmt.Errorf("SSH unavailable")
	}
	ctx, cancel := context.WithCancel(serverctx.WithServerID(context.Background(), "remote"))
	id, err := jobs.Start(ctx, "app.create", "", "demo", "/apps/demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	j := awaitJob(t, jobs, id)
	if got := <-selected; got != "remote" {
		t.Fatal(got)
	}
	if j.ServerID != "remote" || j.Status != "error" {
		t.Fatal(j)
	}
}
func TestActiveJobsSingleConnectionAndRestartRecovery(t *testing.T) {
	jobs := testJobs(t, "sleep 0.4\nexit 0")
	id, err := jobs.Start(context.Background(), "app.create", "", "demo", "/apps/demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	active, err := jobs.ListActive(ctx, "local")
	if err != nil || len(active) != 1 {
		t.Fatalf("query blocked or lost job: %#v %v", active, err)
	}
	awaitJob(t, jobs, id)
	_, err = jobs.database.Exec(`INSERT INTO operation_jobs(id,server_id,kind,resource_name,redirect_to,status,created_at,updated_at) VALUES('orphan','local','app.create','demo','/apps/demo','running',1,1)`)
	if err != nil {
		t.Fatal(err)
	}
	restarted := NewOperationJobs(context.Background(), jobs.repository, jobs.activity, jobs.Exec)
	active, err = restarted.ListActive(ctx, "local")
	if err != nil || len(active) != 0 {
		t.Fatalf("orphan active: %#v %v", active, err)
	}
	orphan, err := restarted.Get(ctx, "orphan")
	if err != nil || orphan.Status != "error" || orphan.Error == nil {
		t.Fatalf("orphan not recovered %#v %v", orphan, err)
	}
}
func TestServiceListDistinguishesUnavailableFromEmpty(t *testing.T) {
	jobs := testJobs(t, "echo 'SSH connection failed' >&2\nexit 1")
	stores := Datastores{Exec: jobs.Exec}
	if _, err := stores.List(context.Background(), nil); err == nil {
		t.Fatal("connection failure became an empty successful list")
	}
	jobs = testJobs(t, "echo 'postgres:list is not a dokku command' >&2\nexit 1")
	stores.Exec = jobs.Exec
	list, err := stores.List(context.Background(), nil)
	if err != nil || len(list) != 0 || list == nil {
		t.Fatalf("missing optional plugins should produce an empty array: %#v %v", list, err)
	}
}

func TestJobsRedactSecretsAcrossOutputChunks(t *testing.T) {
	jobs := testJobs(t, "printf API_TO\nsleep 0.05\nprintf 'KEN=chunked-secret\\n'\nprintf 'postgres://user:db-secret@db/app\\n' >&2\n")
	id, err := jobs.Start(context.Background(), "app.create", "", "demo", "/apps/demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	job := awaitJob(t, jobs, id)
	if job.Status != "success" || strings.Contains(job.Logs, "chunked-secret") || strings.Contains(job.Logs, "db-secret") || !strings.Contains(job.Logs, "API_TOKEN=********") {
		t.Fatalf("unsafe progress: %#v", job)
	}
}

func TestShutdownCancelsAndJoinsJobs(t *testing.T) {
	jobs := testJobs(t, "echo started\nsleep 60\n")
	id, err := jobs.Start(context.Background(), "app.create", "", "demo", "/apps", nil)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		j, err := jobs.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(j.Logs, "started") {
			break
		}
		time.Sleep(time.Millisecond * 10)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	jobs.Shutdown(ctx)
	jobs.mu.Lock()
	live := len(jobs.live)
	jobs.mu.Unlock()
	if live != 0 {
		t.Fatal("workers still running")
	}
	if _, err := jobs.Start(context.Background(), "app.create", "", "other", "/apps", nil); err == nil {
		t.Fatal("accepted work after shutdown")
	}
	jobs.Shutdown(context.Background())
}
