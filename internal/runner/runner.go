// Package runner executes test runs in the background.
//
// Runs are queued in memory and executed by a fixed number of run slots, each
// with its own bounded pool of request workers. Run state (status, progress,
// results) lives in Postgres; the job itself — including the auth headers the
// user supplied — lives only in memory and is never persisted. Consequently a
// run interrupted by a restart cannot be resumed: it is marked failed (at
// shutdown, or at the next boot) and the user starts it again.
package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/executor"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/netguard"
)

// ErrQueueFull is returned by Submit when the queue is at capacity.
var ErrQueueFull = errors.New("run queue is full")

// ErrShuttingDown is returned by Submit after Shutdown has begun.
var ErrShuttingDown = errors.New("runner is shutting down")

// Failure messages stored on runs (shown to users).
const (
	MsgBlocked     = "target resolved to a private or reserved address"
	MsgCancelled   = "cancelled"
	MsgShutdown    = "interrupted by a server restart; start the run again"
	msgTimeoutTmpl = "run exceeded the %s time limit"
)

// Executor runs one test case (see executor.Executor).
type Executor interface {
	Execute(ctx context.Context, input executor.ExecutionInput) (models.Execution, error)
}

// Store is the persistence the runner needs.
type Store interface {
	MarkRunStarted(ctx context.Context, runID uuid.UUID, at time.Time) error
	UpdateRunProgress(ctx context.Context, runID uuid.UUID, passed, failed, skipped int) error
	FinishRun(ctx context.Context, run *models.Run) error
	CreateExecution(ctx context.Context, execution *models.Execution) error
}

// WorkItem is one test case to execute.
type WorkItem struct {
	Endpoint models.Endpoint
	TestCase models.TestCase
}

// Job is a run to execute. Credentials and variables stay in memory only.
type Job struct {
	RunID          uuid.UUID
	TargetURL      string
	Items          []WorkItem
	AuthHeaders    map[string]string
	AltAuthHeaders map[string]string
	Variables      map[string]string
}

// Outcome is the final state of a run.
type Outcome struct {
	Status  models.RunStatus
	Total   int
	Passed  int
	Failed  int
	Skipped int
	Error   string
	// Blocked is true when the target resolved to a disallowed address.
	Blocked bool
}

// Handle tracks a submitted run.
type Handle struct {
	runID     uuid.UUID
	done      chan struct{}
	outcome   Outcome
	cancel    context.CancelFunc
	cancelled atomic.Bool
}

// Done is closed when the run has finished (in any state).
func (h *Handle) Done() <-chan struct{} { return h.done }

// Outcome returns the final state; valid after Done is closed.
func (h *Handle) Outcome() Outcome { return h.outcome }

// Config tunes the runner.
type Config struct {
	// MaxConcurrentRuns is how many runs execute at the same time.
	MaxConcurrentRuns int
	// WorkersPerRun bounds concurrent requests within one run.
	WorkersPerRun int
	// QueueSize bounds runs waiting for a slot.
	QueueSize int
	// RunTimeout caps one run's execution time.
	RunTimeout time.Duration
	// ProgressInterval is how often interim counts are written.
	ProgressInterval time.Duration
}

// DefaultConfig suits a single small free-tier instance.
func DefaultConfig() Config {
	return Config{
		MaxConcurrentRuns: 2,
		WorkersPerRun:     10,
		QueueSize:         50,
		RunTimeout:        15 * time.Minute,
		ProgressInterval:  time.Second,
	}
}

// Runner executes jobs in the background.
type Runner struct {
	cfg    Config
	exec   Executor
	store  Store
	logger *slog.Logger
	now    func() time.Time

	// qmu guards queue sends against close in Shutdown.
	qmu      sync.Mutex
	queue    chan *queued
	stopping bool

	baseCtx context.Context
	stopAll context.CancelFunc
	slots   sync.WaitGroup
	mu      sync.Mutex
	handles map[uuid.UUID]*Handle
}

type queued struct {
	job    Job
	handle *Handle
	ctx    context.Context
}

// New creates a Runner; call Start to begin processing.
func New(cfg Config, exec Executor, store Store, logger *slog.Logger) *Runner {
	def := DefaultConfig()
	if cfg.MaxConcurrentRuns <= 0 {
		cfg.MaxConcurrentRuns = def.MaxConcurrentRuns
	}
	if cfg.WorkersPerRun <= 0 {
		cfg.WorkersPerRun = def.WorkersPerRun
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = def.QueueSize
	}
	if cfg.RunTimeout <= 0 {
		cfg.RunTimeout = def.RunTimeout
	}
	if cfg.ProgressInterval <= 0 {
		cfg.ProgressInterval = def.ProgressInterval
	}
	if logger == nil {
		logger = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Runner{
		cfg:     cfg,
		exec:    exec,
		store:   store,
		logger:  logger,
		now:     func() time.Time { return time.Now().UTC() },
		queue:   make(chan *queued, cfg.QueueSize),
		baseCtx: ctx,
		stopAll: cancel,
		handles: map[uuid.UUID]*Handle{},
	}
}

// Start launches the run slots.
func (r *Runner) Start() {
	for i := 0; i < r.cfg.MaxConcurrentRuns; i++ {
		r.slots.Add(1)
		go func() {
			defer r.slots.Done()
			for q := range r.queue {
				r.execute(q)
			}
		}()
	}
}

// Submit queues a job. The run must already exist with status "queued".
func (r *Runner) Submit(job Job) (*Handle, error) {
	r.qmu.Lock()
	defer r.qmu.Unlock()
	if r.stopping {
		return nil, ErrShuttingDown
	}
	ctx, cancel := context.WithCancel(r.baseCtx)
	h := &Handle{runID: job.RunID, done: make(chan struct{}), cancel: cancel}

	r.mu.Lock()
	r.handles[job.RunID] = h
	r.mu.Unlock()

	select {
	case r.queue <- &queued{job: job, handle: h, ctx: ctx}:
		return h, nil
	default:
		r.forget(job.RunID)
		cancel()
		return nil, ErrQueueFull
	}
}

// Cancel requests cancellation of an active run. It returns false if the run
// is not known to this runner (already finished, or from a previous process).
func (r *Runner) Cancel(runID uuid.UUID) bool {
	r.mu.Lock()
	h, ok := r.handles[runID]
	r.mu.Unlock()
	if !ok {
		return false
	}
	h.cancelled.Store(true)
	h.cancel()
	return true
}

// Handle returns the handle of an active run, if any.
func (r *Runner) Handle(runID uuid.UUID) (*Handle, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.handles[runID]
	return h, ok
}

// Shutdown stops accepting work, interrupts active and queued runs (they are
// finished as failed with partial results) and waits for the slots to exit.
func (r *Runner) Shutdown(ctx context.Context) error {
	r.qmu.Lock()
	if r.stopping {
		r.qmu.Unlock()
		return nil
	}
	r.stopping = true
	r.stopAll()
	close(r.queue)
	r.qmu.Unlock()

	done := make(chan struct{})
	go func() {
		r.slots.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runner) forget(runID uuid.UUID) {
	r.mu.Lock()
	delete(r.handles, runID)
	r.mu.Unlock()
}

// execute runs one job to completion and records its outcome.
func (r *Runner) execute(q *queued) {
	h := q.handle
	defer func() {
		r.forget(h.runID)
		close(h.done)
	}()
	persistCtx := context.WithoutCancel(r.baseCtx)

	// Cancelled (or shut down) while still queued: finish without executing.
	if q.ctx.Err() != nil {
		h.outcome = r.finalOutcome(h, q.ctx, Outcome{}, false)
		r.finish(persistCtx, h.runID, h.outcome)
		return
	}

	if err := r.store.MarkRunStarted(persistCtx, h.runID, r.now()); err != nil {
		r.logger.Error("mark run started", "error", err, "run_id", h.runID)
	}

	runCtx, cancel := context.WithTimeout(q.ctx, r.cfg.RunTimeout)
	defer cancel()

	counts, blocked := r.runItems(runCtx, cancel, persistCtx, q.job)
	h.outcome = r.finalOutcome(h, runCtx, counts, blocked)
	r.finish(persistCtx, h.runID, h.outcome)
}

func (r *Runner) finalOutcome(h *Handle, runCtx context.Context, counts Outcome, blocked bool) Outcome {
	o := counts
	o.Total = o.Passed + o.Failed
	o.Status = models.RunStatusCompleted
	switch {
	case blocked:
		o.Status, o.Error, o.Blocked = models.RunStatusFailed, MsgBlocked, true
	case h.cancelled.Load():
		o.Status, o.Error = models.RunStatusCancelled, MsgCancelled
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		o.Status, o.Error = models.RunStatusFailed, fmt.Sprintf(msgTimeoutTmpl, r.cfg.RunTimeout)
	case runCtx.Err() != nil:
		o.Status, o.Error = models.RunStatusFailed, MsgShutdown
	}
	return o
}

func (r *Runner) finish(ctx context.Context, runID uuid.UUID, o Outcome) {
	finished := r.now()
	run := &models.Run{
		ID:         runID,
		Status:     o.Status,
		Total:      o.Total,
		Passed:     o.Passed,
		Failed:     o.Failed,
		Skipped:    o.Skipped,
		Error:      o.Error,
		FinishedAt: &finished,
	}
	if err := r.store.FinishRun(ctx, run); err != nil {
		r.logger.Error("finish run", "error", err, "run_id", runID)
	}
}

// runItems executes all work items with a bounded worker pool, persisting each
// result and periodically recording progress.
func (r *Runner) runItems(ctx context.Context, cancel context.CancelFunc, persistCtx context.Context, job Job) (Outcome, bool) {
	var blocked atomic.Bool
	var skipped atomic.Int64
	sem := make(chan struct{}, r.cfg.WorkersPerRun)
	results := make(chan models.Execution, r.cfg.WorkersPerRun)

	go func() {
		var wg sync.WaitGroup
		for _, item := range job.Items {
			if ctx.Err() != nil {
				break
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(item WorkItem) {
				defer wg.Done()
				defer func() { <-sem }()
				if ctx.Err() != nil {
					return
				}
				res, err := r.exec.Execute(ctx, executor.ExecutionInput{
					TargetURL:      job.TargetURL,
					Endpoint:       item.Endpoint,
					TestCase:       item.TestCase,
					AuthHeaders:    job.AuthHeaders,
					AltAuthHeaders: job.AltAuthHeaders,
					Variables:      job.Variables,
				})
				switch {
				case err == nil:
					results <- res
				case errors.Is(err, executor.ErrSkipped):
					skipped.Add(1)
				case netguard.IsBlocked(err):
					blocked.Store(true)
					cancel() // abort the whole run
				case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
					// run cancelled or timed out; nothing to record
				default:
					r.logger.Error("execute test case", "error", err, "run_id", job.RunID, "test_case_id", item.TestCase.ID)
				}
			}(item)
		}
		wg.Wait()
		close(results)
	}()

	var o Outcome
	ticker := time.NewTicker(r.cfg.ProgressInterval)
	defer ticker.Stop()
	dirty := false
	for {
		select {
		case res, ok := <-results:
			if !ok {
				o.Skipped = int(skipped.Load())
				return o, blocked.Load()
			}
			if res.Passed {
				o.Passed++
			} else {
				o.Failed++
			}
			res.RunID = &job.RunID
			if err := r.store.CreateExecution(persistCtx, &res); err != nil {
				r.logger.Error("persist execution", "error", err, "run_id", job.RunID)
			}
			dirty = true
		case <-ticker.C:
			if dirty {
				if err := r.store.UpdateRunProgress(persistCtx, job.RunID, o.Passed, o.Failed, int(skipped.Load())); err != nil {
					r.logger.Error("update run progress", "error", err, "run_id", job.RunID)
				}
				dirty = false
			}
		}
	}
}
