package runner

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/executor"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/netguard"
)

// fakeStore records what the runner persisted.
type fakeStore struct {
	mu         sync.Mutex
	started    map[uuid.UUID]bool
	progress   int
	finished   map[uuid.UUID]models.Run
	executions []models.Execution
}

func newStore() *fakeStore {
	return &fakeStore{started: map[uuid.UUID]bool{}, finished: map[uuid.UUID]models.Run{}}
}

func (s *fakeStore) MarkRunStarted(_ context.Context, id uuid.UUID, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.started[id] = true
	return nil
}
func (s *fakeStore) UpdateRunProgress(context.Context, uuid.UUID, int, int, int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress++
	return nil
}
func (s *fakeStore) FinishRun(_ context.Context, run *models.Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finished[run.ID] = *run
	return nil
}
func (s *fakeStore) CreateExecution(_ context.Context, e *models.Execution) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.executions = append(s.executions, *e)
	return nil
}
func (s *fakeStore) finishedRun(id uuid.UUID) models.Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finished[id]
}

// fakeExec passes every other case, optionally blocking until released.
type fakeExec struct {
	delay   time.Duration
	err     func(n int64) error
	calls   atomic.Int64
	active  atomic.Int64
	peak    atomic.Int64
	release chan struct{} // if non-nil, Execute waits for it (or ctx)
}

func (f *fakeExec) Execute(ctx context.Context, in executor.ExecutionInput) (models.Execution, error) {
	n := f.calls.Add(1)
	cur := f.active.Add(1)
	defer f.active.Add(-1)
	for {
		old := f.peak.Load()
		if cur <= old || f.peak.CompareAndSwap(old, cur) {
			break
		}
	}
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return models.Execution{}, ctx.Err()
		}
	}
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return models.Execution{}, ctx.Err()
		}
	}
	if f.err != nil {
		if err := f.err(n); err != nil {
			return models.Execution{}, err
		}
	}
	return models.Execution{TestCaseID: in.TestCase.ID, ActualStatus: 200, Passed: n%2 == 0}, nil
}

func job(n int) Job {
	items := make([]WorkItem, n)
	for i := range items {
		items[i] = WorkItem{TestCase: models.TestCase{ID: uuid.New()}}
	}
	return Job{RunID: uuid.New(), TargetURL: "http://x", Items: items}
}

func newRunner(t *testing.T, cfg Config, exec Executor, store *fakeStore) *Runner {
	t.Helper()
	cfg.ProgressInterval = 5 * time.Millisecond
	r := New(cfg, exec, store, nil)
	r.Start()
	t.Cleanup(func() { _ = r.Shutdown(context.Background()) })
	return r
}

func wait(t *testing.T, h *Handle) Outcome {
	t.Helper()
	select {
	case <-h.Done():
		return h.Outcome()
	case <-time.After(5 * time.Second):
		t.Fatal("run did not finish")
		return Outcome{}
	}
}

func TestRunner_CompletesAndPersists(t *testing.T) {
	store := newStore()
	exec := &fakeExec{delay: 2 * time.Millisecond}
	r := newRunner(t, Config{WorkersPerRun: 3}, exec, store)

	j := job(20)
	h, err := r.Submit(j)
	if err != nil {
		t.Fatal(err)
	}
	o := wait(t, h)
	if o.Status != models.RunStatusCompleted || o.Total != 20 || o.Passed != 10 || o.Failed != 10 {
		t.Fatalf("outcome = %+v", o)
	}
	if peak := exec.peak.Load(); peak > 3 {
		t.Fatalf("peak concurrency %d exceeds WorkersPerRun 3", peak)
	}
	if !store.started[j.RunID] || store.progress == 0 || len(store.executions) != 20 {
		t.Fatalf("started=%v progress=%d executions=%d", store.started[j.RunID], store.progress, len(store.executions))
	}
	for _, e := range store.executions {
		if e.RunID == nil || *e.RunID != j.RunID {
			t.Fatal("executions must be linked to their run")
		}
	}
	if f := store.finishedRun(j.RunID); f.Status != models.RunStatusCompleted || f.FinishedAt == nil || f.Total != 20 {
		t.Fatalf("finished run = %+v", f)
	}
	if _, ok := r.Handle(j.RunID); ok {
		t.Fatal("finished runs must be forgotten")
	}
}

func TestRunner_CancelWhileRunning(t *testing.T) {
	store := newStore()
	exec := &fakeExec{release: make(chan struct{})}
	r := newRunner(t, Config{WorkersPerRun: 2}, exec, store)

	j := job(10)
	h, _ := r.Submit(j)
	for exec.calls.Load() < 2 { // wait until workers are busy
		time.Sleep(time.Millisecond)
	}
	if !r.Cancel(j.RunID) {
		t.Fatal("Cancel returned false for an active run")
	}
	o := wait(t, h)
	if o.Status != models.RunStatusCancelled || o.Error != MsgCancelled || o.Total != 0 {
		t.Fatalf("outcome = %+v; in-flight requests are dropped, not recorded", o)
	}
	if r.Cancel(j.RunID) {
		t.Fatal("Cancel must return false once the run is finished")
	}
}

func TestRunner_CancelWhileQueued(t *testing.T) {
	store := newStore()
	exec := &fakeExec{release: make(chan struct{})}
	r := newRunner(t, Config{MaxConcurrentRuns: 1, WorkersPerRun: 1}, exec, store)

	first, _ := r.Submit(job(1))
	for exec.calls.Load() < 1 {
		time.Sleep(time.Millisecond)
	}
	queuedJob := job(5)
	h, _ := r.Submit(queuedJob)
	r.Cancel(queuedJob.RunID)
	close(exec.release)

	wait(t, first)
	o := wait(t, h)
	if o.Status != models.RunStatusCancelled || store.started[queuedJob.RunID] {
		t.Fatalf("queued run cancelled before start: outcome=%+v started=%v", o, store.started[queuedJob.RunID])
	}
	if exec.calls.Load() != 1 {
		t.Fatalf("calls = %d; the cancelled queued run must not execute", exec.calls.Load())
	}
}

func TestRunner_Timeout(t *testing.T) {
	store := newStore()
	r := newRunner(t, Config{WorkersPerRun: 1, RunTimeout: 30 * time.Millisecond}, &fakeExec{delay: 20 * time.Millisecond}, store)
	h, _ := r.Submit(job(50))
	o := wait(t, h)
	if o.Status != models.RunStatusFailed || o.Error != fmt.Sprintf(msgTimeoutTmpl, 30*time.Millisecond) {
		t.Fatalf("outcome = %+v", o)
	}
	if o.Total == 0 || o.Total >= 50 {
		t.Fatalf("total = %d; partial results up to the timeout are kept", o.Total)
	}
}

func TestRunner_BlockedTargetAbortsRun(t *testing.T) {
	store := newStore()
	exec := &fakeExec{err: func(n int64) error {
		if n == 3 {
			return fmt.Errorf("send: %w", netguard.ErrBlockedAddress)
		}
		return nil
	}, delay: time.Millisecond}
	r := newRunner(t, Config{WorkersPerRun: 1}, exec, store)
	h, _ := r.Submit(job(100))
	o := wait(t, h)
	if o.Status != models.RunStatusFailed || !o.Blocked || o.Error != MsgBlocked {
		t.Fatalf("outcome = %+v", o)
	}
	if exec.calls.Load() >= 100 {
		t.Fatal("a blocked destination must stop the run early")
	}
}

func TestRunner_SkippedCases(t *testing.T) {
	store := newStore()
	exec := &fakeExec{err: func(n int64) error {
		if n <= 2 {
			return executor.ErrSkipped
		}
		return nil
	}}
	r := newRunner(t, Config{WorkersPerRun: 1}, exec, store)
	h, _ := r.Submit(job(5))
	o := wait(t, h)
	if o.Skipped != 2 || o.Total != 3 || len(store.executions) != 3 {
		t.Fatalf("outcome = %+v, executions = %d", o, len(store.executions))
	}
}

func TestRunner_QueueFull(t *testing.T) {
	store := newStore()
	exec := &fakeExec{release: make(chan struct{})}
	defer close(exec.release)
	r := newRunner(t, Config{MaxConcurrentRuns: 1, QueueSize: 1, WorkersPerRun: 1}, exec, store)

	if _, err := r.Submit(job(1)); err != nil { // picked up by the slot
		t.Fatal(err)
	}
	for exec.calls.Load() < 1 {
		time.Sleep(time.Millisecond)
	}
	if _, err := r.Submit(job(1)); err != nil { // fills the queue
		t.Fatal(err)
	}
	if _, err := r.Submit(job(1)); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("err = %v, want ErrQueueFull", err)
	}
}

func TestRunner_ShutdownFailsActiveRuns(t *testing.T) {
	store := newStore()
	exec := &fakeExec{release: make(chan struct{})}
	r := New(Config{MaxConcurrentRuns: 1, WorkersPerRun: 1, ProgressInterval: 5 * time.Millisecond}, exec, store, nil)
	r.Start()

	active := job(3)
	h1, _ := r.Submit(active)
	for exec.calls.Load() < 1 {
		time.Sleep(time.Millisecond)
	}
	waiting := job(3)
	h2, _ := r.Submit(waiting)

	if err := r.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, h := range []*Handle{h1, h2} {
		if o := wait(t, h); o.Status != models.RunStatusFailed || o.Error != MsgShutdown {
			t.Fatalf("outcome after shutdown = %+v", o)
		}
	}
	if _, err := r.Submit(job(1)); !errors.Is(err, ErrShuttingDown) {
		t.Fatalf("Submit after shutdown: err = %v", err)
	}
}
