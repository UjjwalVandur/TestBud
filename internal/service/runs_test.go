package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/executor"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/netguard"
	"github.com/UjjwalVandur/TestBud/internal/runner"
)

// blockingExecutor holds every request until released (or cancelled).
type blockingExecutor struct{ release chan struct{} }

func (b blockingExecutor) Execute(ctx context.Context, in executor.ExecutionInput) (models.Execution, error) {
	select {
	case <-b.release:
		return models.Execution{TestCaseID: in.TestCase.ID, ActualStatus: 200, Passed: true}, nil
	case <-ctx.Done():
		return models.Execution{}, ctx.Err()
	}
}

func waitFinished(t *testing.T, runs *fakeRunRepo) *models.Run {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if f := runs.finishedRuns(); len(f) > 0 {
			return f[len(f)-1]
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("run was not finished")
	return nil
}

func TestStartRun_ReturnsQueuedRunAndExecutesInBackground(t *testing.T) {
	runs := &fakeRunRepo{}
	execRepo := &fakeExecRepo{}
	svc := buildExecSvc(svcOpts{runs: runs, execRepo: execRepo, policy: netguard.Policy{AllowPrivate: true}})

	item, err := svc.StartRun(context.Background(), execInput("http://localhost:8080"))
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != "queued" || item.PlannedTotal != 3 || item.QueuedAt == "" {
		t.Fatalf("StartRun = %+v, want a queued run planning 3 cases", item)
	}
	fin := waitFinished(t, runs)
	if fin.ID != item.RunID || fin.Status != models.RunStatusCompleted || fin.Total != 3 {
		t.Fatalf("finished run = %+v", fin)
	}
}

func TestGetRun_IsOwnerScoped(t *testing.T) {
	runID := uuid.New()
	runs := &fakeRunRepo{runsByID: map[uuid.UUID]*models.Run{
		runID: {ID: runID, Status: models.RunStatusRunning, PlannedTotal: 10, Total: 4, Passed: 3, Failed: 1, QueuedAt: time.Now(), StartedAt: time.Now()},
	}}
	item, err := buildExecSvc(svcOpts{runs: runs}).GetRun(context.Background(), testUser, runID)
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != "running" || item.Total != 4 || item.PlannedTotal != 10 {
		t.Fatalf("GetRun = %+v", item)
	}
	if _, err := buildExecSvc(svcOpts{runs: runs, ownership: ownedBy(uuid.New())}).GetRun(context.Background(), testUser, runID); kindOf(err) != KindNotFound {
		t.Fatalf("other tenant: err = %v, want not found", err)
	}
}

func TestCancelRun_ActiveRun(t *testing.T) {
	runs := &fakeRunRepo{runsByID: map[uuid.UUID]*models.Run{}}
	exec := blockingExecutor{release: make(chan struct{})}
	svc := buildExecSvc(svcOpts{runs: runs, exec: exec, policy: netguard.Policy{AllowPrivate: true}})

	item, err := svc.StartRun(context.Background(), execInput("http://localhost:8080"))
	if err != nil {
		t.Fatal(err)
	}
	runs.mu.Lock()
	runs.runsByID[item.RunID] = runs.created[0]
	runs.mu.Unlock()

	cancelled, err := svc.CancelRun(context.Background(), testUser, item.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != "cancelled" {
		t.Fatalf("CancelRun = %+v", cancelled)
	}
	if fin := waitFinished(t, runs); fin.Status != models.RunStatusCancelled || fin.Error != runner.MsgCancelled {
		t.Fatalf("finished run = %+v", fin)
	}
}

func TestCancelRun_OrphanedAndFinishedRuns(t *testing.T) {
	orphan, done := uuid.New(), uuid.New()
	finishedAt := time.Now()
	runs := &fakeRunRepo{runsByID: map[uuid.UUID]*models.Run{
		orphan: {ID: orphan, Status: models.RunStatusRunning, QueuedAt: time.Now(), StartedAt: time.Now()},
		done:   {ID: done, Status: models.RunStatusCompleted, QueuedAt: time.Now(), StartedAt: time.Now(), FinishedAt: &finishedAt},
	}}
	svc := buildExecSvc(svcOpts{runs: runs})

	item, err := svc.CancelRun(context.Background(), testUser, orphan)
	if err != nil || item.Status != "cancelled" {
		t.Fatalf("orphaned run: %+v, %v", item, err)
	}
	if f := runs.finishedRuns(); len(f) != 1 || f[0].Status != models.RunStatusCancelled {
		t.Fatalf("orphaned run must be finalised in the database: %+v", f)
	}

	item, err = svc.CancelRun(context.Background(), testUser, done)
	if err != nil || item.Status != "completed" {
		t.Fatalf("cancelling a finished run must be a no-op: %+v, %v", item, err)
	}
}

// fullQueue rejects every submission.
type fullQueue struct{}

func (fullQueue) Submit(runner.Job) (*runner.Handle, error) { return nil, runner.ErrQueueFull }
func (fullQueue) Cancel(uuid.UUID) bool                     { return false }

func TestStartRun_QueueFullDoesNotLeaveQueuedRunBehind(t *testing.T) {
	runs := &fakeRunRepo{}
	svc := NewExecutionService(ExecutionServiceDeps{
		SchemaRepo: oneEndpoint(2), ExecRepo: &fakeExecRepo{}, RunRepo: runs, Ownership: ownedBy(testUser),
		Runner: fullQueue{}, NetPolicy: netguard.Policy{AllowPrivate: true}, Limits: DefaultLimits(),
	})
	_, err := svc.StartRun(context.Background(), execInput("http://localhost:8080"))
	if e := AsError(err); e == nil || e.Code != "server_busy" || e.Kind != KindQuota {
		t.Fatalf("err = %v, want server_busy", err)
	}
	if f := runs.finishedRuns(); len(f) != 1 || f[0].Status != models.RunStatusFailed {
		t.Fatalf("the unqueued run must be marked failed, got %+v", f)
	}
}
