package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/generator"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/netguard"
	"github.com/UjjwalVandur/TestBud/internal/repository"
	"github.com/UjjwalVandur/TestBud/internal/runner"
)

const (
	defaultRunsListed = 50
	maxRunsListed     = 100
	// maxSchemaExecutions caps the schema-wide (all runs) execution listing.
	maxSchemaExecutions = 1000
)

// ExecuteSchemaInput holds the parameters for running all test cases of a schema.
type ExecuteSchemaInput struct {
	UserID         uuid.UUID
	SchemaID       uuid.UUID
	TargetURL      string
	AuthHeaders    map[string]string
	AltAuthHeaders map[string]string
	// Variables override project variables for this run only.
	Variables map[string]string
}

// ExecutionRunResult summarises the outcome of a finished run (legacy
// synchronous endpoint).
type ExecutionRunResult struct {
	RunID    uuid.UUID `json:"run_id"`
	SchemaID uuid.UUID `json:"schema_id"`
	Status   string    `json:"status"`
	Total    int       `json:"total"`
	Passed   int       `json:"passed"`
	Failed   int       `json:"failed"`
	// Skipped counts cases that could not run with this configuration
	// (e.g. other-user probes without alt_auth_headers).
	Skipped int `json:"skipped"`
}

// RunQueue is the background runner (see package runner).
type RunQueue interface {
	Submit(job runner.Job) (*runner.Handle, error)
	Cancel(runID uuid.UUID) bool
}

// VariablesLookup loads a project's variables.
type VariablesLookup interface {
	ProjectVariables(ctx context.Context, projectID uuid.UUID) (map[string]string, error)
}

// TargetVerifier reports whether a host is a verified target of a project.
type TargetVerifier interface {
	IsHostVerified(ctx context.Context, projectID uuid.UUID, host string) (bool, error)
}

// ExecutionServiceDeps wires an ExecutionService.
type ExecutionServiceDeps struct {
	SchemaRepo repository.SchemaRepository
	ExecRepo   repository.ExecutionRepository
	RunRepo    repository.RunRepository
	Ownership  OwnershipLookup
	Variables  VariablesLookup // optional
	Runner     RunQueue
	// NetPolicy validates target URLs before a run is queued (the executor's
	// dialer enforces the same policy at connect time).
	NetPolicy netguard.Policy
	// Targets, when non-nil, requires the target host to be a verified
	// target of the schema's project (strict target policy).
	Targets TargetVerifier
	Limits  Limits
	Logger  *slog.Logger
}

// ExecutionService validates, queues and reports on test runs.
type ExecutionService struct {
	schemaRepo repository.SchemaRepository
	execRepo   repository.ExecutionRepository
	runRepo    repository.RunRepository
	access     Access
	variables  VariablesLookup
	runner     RunQueue
	netPolicy  netguard.Policy
	targets    TargetVerifier
	limits     Limits
	logger     *slog.Logger
	now        func() time.Time
}

// NewExecutionService creates a new ExecutionService.
func NewExecutionService(deps ExecutionServiceDeps) *ExecutionService {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &ExecutionService{
		schemaRepo: deps.SchemaRepo,
		execRepo:   deps.ExecRepo,
		runRepo:    deps.RunRepo,
		access:     NewAccess(deps.Ownership),
		variables:  deps.Variables,
		runner:     deps.Runner,
		netPolicy:  deps.NetPolicy,
		targets:    deps.Targets,
		limits:     deps.Limits,
		logger:     logger,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

// StartRun validates the request, records a queued run and hands it to the
// background runner. It returns immediately; poll GetRun for progress.
func (s *ExecutionService) StartRun(ctx context.Context, input ExecuteSchemaInput) (RunItem, error) {
	run, _, err := s.enqueue(ctx, input)
	if err != nil {
		return RunItem{}, err
	}
	return toRunItem(*run), nil
}

// ExecuteSchemaTests is the legacy synchronous API: it queues a run and waits
// for it to finish. If the caller goes away, the run is cancelled.
func (s *ExecutionService) ExecuteSchemaTests(ctx context.Context, input ExecuteSchemaInput) (ExecutionRunResult, error) {
	run, handle, err := s.enqueue(ctx, input)
	if err != nil {
		return ExecutionRunResult{}, err
	}
	select {
	case <-handle.Done():
	case <-ctx.Done():
		s.runner.Cancel(run.ID)
		<-handle.Done()
	}
	o := handle.Outcome()
	if o.Blocked {
		return ExecutionRunResult{}, Forbidden("target_not_allowed", runner.MsgBlocked)
	}
	return ExecutionRunResult{
		RunID:    run.ID,
		SchemaID: input.SchemaID,
		Status:   string(o.Status),
		Total:    o.Total,
		Passed:   o.Passed,
		Failed:   o.Failed,
		Skipped:  o.Skipped,
	}, nil
}

// enqueue performs every check that can fail fast, then creates and submits the run.
func (s *ExecutionService) enqueue(ctx context.Context, input ExecuteSchemaInput) (*models.Run, *runner.Handle, error) {
	if err := s.access.Schema(ctx, input.UserID, input.SchemaID); err != nil {
		return nil, nil, err
	}

	targetURL, err := s.netPolicy.ValidateURL(input.TargetURL)
	if err != nil {
		if netguard.IsBlocked(err) {
			return nil, nil, Forbidden("target_not_allowed", "target URL points to a private or reserved address")
		}
		return nil, nil, Invalid("target_url: %s", err.Error())
	}
	if err := ValidateVariables(input.Variables); err != nil {
		return nil, nil, err
	}

	schema, err := s.schemaRepo.FindByID(ctx, input.SchemaID)
	if err != nil {
		return nil, nil, err
	}
	if schema == nil {
		return nil, nil, NotFound("schema")
	}

	// Project variables, overridden by per-run variables.
	variables := map[string]string{}
	if s.variables != nil {
		projectVars, err := s.variables.ProjectVariables(ctx, schema.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		for k, v := range projectVars {
			variables[k] = v
		}
	}
	for k, v := range input.Variables {
		variables[k] = v
	}

	if s.targets != nil {
		host := targetURL.Hostname()
		ok, err := s.targets.IsHostVerified(ctx, schema.ProjectID, host)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, Forbidden("target_not_verified",
				fmt.Sprintf("target host %q is not verified for this project; add it as a project target and complete verification first", host))
		}
	}

	if err := s.checkRunQuota(ctx, input.UserID); err != nil {
		return nil, nil, err
	}

	endpoints, err := s.schemaRepo.GetEndpointsWithTestCases(ctx, input.SchemaID)
	if err != nil {
		return nil, nil, fmt.Errorf("load endpoints: %w", err)
	}
	var items []runner.WorkItem
	for _, ep := range endpoints {
		for _, tc := range ep.TestCases {
			items = append(items, runner.WorkItem{Endpoint: ep, TestCase: tc})
		}
	}
	if s.limits.MaxTestCasesPerRun > 0 && len(items) > s.limits.MaxTestCasesPerRun {
		return nil, nil, QuotaExceeded("run_too_large",
			fmt.Sprintf("schema has %d test cases; a run may execute at most %d", len(items), s.limits.MaxTestCasesPerRun))
	}

	now := s.now()
	run := &models.Run{
		SchemaID:     input.SchemaID,
		TriggeredBy:  input.UserID,
		TargetURL:    targetURL.String(),
		Status:       models.RunStatusQueued,
		PlannedTotal: len(items),
		QueuedAt:     now,
		StartedAt:    now,
	}
	if err := s.runRepo.CreateRun(ctx, run); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, nil, Conflict("run_in_progress", "another run is already queued or running for your account")
		}
		return nil, nil, err
	}

	handle, err := s.runner.Submit(runner.Job{
		RunID:          run.ID,
		TargetURL:      targetURL.String(),
		Items:          items,
		AuthHeaders:    input.AuthHeaders,
		AltAuthHeaders: input.AltAuthHeaders,
		Variables:      variables,
	})
	if err != nil {
		// Never leave a queued run behind that nothing will execute.
		finished := s.now()
		run.Status, run.Error, run.FinishedAt = models.RunStatusFailed, "the server is busy; try again shortly", &finished
		if ferr := s.runRepo.FinishRun(context.WithoutCancel(ctx), run); ferr != nil {
			s.logger.Error("fail unqueued run", "error", ferr, "run_id", run.ID)
		}
		if errors.Is(err, runner.ErrQueueFull) {
			return nil, nil, QuotaExceeded("server_busy", "too many runs are queued right now; try again shortly")
		}
		return nil, nil, &Error{Kind: KindConflict, Code: "server_unavailable", Message: "the server is restarting; try again shortly", Err: err}
	}
	return run, handle, nil
}

func (s *ExecutionService) checkRunQuota(ctx context.Context, userID uuid.UUID) error {
	active, err := s.runRepo.HasActiveRun(ctx, userID)
	if err != nil {
		return err
	}
	if active {
		return Conflict("run_in_progress", "another run is already queued or running for your account")
	}
	if s.limits.MaxRunsPerUserPerDay > 0 {
		n, err := s.runRepo.CountRunsByUserSince(ctx, userID, s.now().Add(-24*time.Hour))
		if err != nil {
			return err
		}
		if int(n) >= s.limits.MaxRunsPerUserPerDay {
			return QuotaExceeded("daily_run_limit", fmt.Sprintf("daily run limit reached (%d runs per 24 hours)", s.limits.MaxRunsPerUserPerDay))
		}
	}
	return nil
}

// RunItem is the API representation of a run.
type RunItem struct {
	RunID     uuid.UUID `json:"run_id"`
	SchemaID  uuid.UUID `json:"schema_id"`
	TargetURL string    `json:"target_url"`
	// Status is queued, running, completed, failed or cancelled.
	Status string `json:"status"`
	// PlannedTotal is how many test cases the run will execute; Total counts
	// those executed so far (progress while running).
	PlannedTotal int     `json:"planned_total"`
	Total        int     `json:"total"`
	Passed       int     `json:"passed"`
	Failed       int     `json:"failed"`
	Skipped      int     `json:"skipped"`
	Error        string  `json:"error,omitempty"`
	QueuedAt     string  `json:"queued_at"`
	StartedAt    string  `json:"started_at"`
	FinishedAt   *string `json:"finished_at"`
}

func toRunItem(r models.Run) RunItem {
	item := RunItem{
		RunID:        r.ID,
		SchemaID:     r.SchemaID,
		TargetURL:    r.TargetURL,
		Status:       string(r.Status),
		PlannedTotal: r.PlannedTotal,
		Total:        r.Total,
		Passed:       r.Passed,
		Failed:       r.Failed,
		Skipped:      r.Skipped,
		Error:        r.Error,
		QueuedAt:     formatTime(r.QueuedAt),
		StartedAt:    formatTime(r.StartedAt),
	}
	if r.FinishedAt != nil {
		f := formatTime(*r.FinishedAt)
		item.FinishedAt = &f
	}
	return item
}

// GetRun returns one run (with live progress while it executes).
func (s *ExecutionService) GetRun(ctx context.Context, userID, runID uuid.UUID) (RunItem, error) {
	if err := s.access.Run(ctx, userID, runID); err != nil {
		return RunItem{}, err
	}
	run, err := s.runRepo.FindRunByID(ctx, runID)
	if err != nil {
		return RunItem{}, err
	}
	if run == nil {
		return RunItem{}, NotFound("run")
	}
	return toRunItem(*run), nil
}

// CancelRun cancels a queued or running run. Cancelling a finished run is a
// no-op that returns its final state.
func (s *ExecutionService) CancelRun(ctx context.Context, userID, runID uuid.UUID) (RunItem, error) {
	if err := s.access.Run(ctx, userID, runID); err != nil {
		return RunItem{}, err
	}
	run, err := s.runRepo.FindRunByID(ctx, runID)
	if err != nil {
		return RunItem{}, err
	}
	if run == nil {
		return RunItem{}, NotFound("run")
	}
	if !run.Status.IsActive() {
		return toRunItem(*run), nil
	}
	if !s.runner.Cancel(runID) {
		// Active in the database but unknown to this process (e.g. orphaned
		// by a crash before boot recovery ran): finalise it directly.
		finished := s.now()
		run.Status, run.Error, run.FinishedAt = models.RunStatusCancelled, runner.MsgCancelled, &finished
		if err := s.runRepo.FinishRun(ctx, run); err != nil {
			return RunItem{}, err
		}
		return toRunItem(*run), nil
	}
	// The runner finalises the run asynchronously; report the request.
	run.Status = models.RunStatusCancelled
	run.Error = runner.MsgCancelled
	return toRunItem(*run), nil
}

// ListRuns returns a page of runs for a schema, newest first. Pass the last
// item's queued_at as before to fetch the next page.
func (s *ExecutionService) ListRuns(ctx context.Context, userID, schemaID uuid.UUID, before *time.Time, limit int) ([]RunItem, error) {
	if err := s.access.Schema(ctx, userID, schemaID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultRunsListed
	}
	if limit > maxRunsListed {
		limit = maxRunsListed
	}
	runs, err := s.runRepo.ListRunsBySchema(ctx, schemaID, before, limit)
	if err != nil {
		return nil, err
	}
	items := make([]RunItem, 0, len(runs))
	for _, r := range runs {
		items = append(items, toRunItem(r))
	}
	return items, nil
}

// ExecutionItem is a single execution record in the dashboard list view.
type ExecutionItem struct {
	ExecutionID    uuid.UUID  `json:"execution_id"`
	RunID          *uuid.UUID `json:"run_id"`
	TestCaseID     uuid.UUID  `json:"test_case_id"`
	Category       string     `json:"category"`
	ExpectedStatus int        `json:"expected_status"`
	ActualStatus   int        `json:"actual_status"`
	ResponseMs     int64      `json:"response_ms"`
	Passed         bool       `json:"passed"`
	RanAt          string     `json:"ran_at"`

	RuleID   string `json:"rule_id"`
	Name     string `json:"name"`
	Expected string `json:"expected"` // accepted statuses, e.g. "201" or "4xx"
	// FailureReasons explain why the case failed (empty when passed).
	FailureReasons  []string `json:"failure_reasons"`
	ResponseSnippet string   `json:"response_snippet,omitempty"`
}

// ExecutionSummary provides aggregate statistics for all executions of a schema.
type ExecutionSummary struct {
	Total         int     `json:"total"`
	Passed        int     `json:"passed"`
	Failed        int     `json:"failed"`
	AvgResponseMs float64 `json:"avg_response_ms"`
}

// ExecutionListResult is the full DTO returned by ListExecutions.
type ExecutionListResult struct {
	SchemaID   uuid.UUID        `json:"schema_id"`
	Summary    ExecutionSummary `json:"summary"`
	Executions []ExecutionItem  `json:"executions"`
}

// ListExecutions returns execution records for the given schema with summary
// stats. When runID is set, only that run's executions are returned.
// Used by the dashboard execution history view and the CLI.
func (s *ExecutionService) ListExecutions(ctx context.Context, userID, schemaID, runID uuid.UUID) (*ExecutionListResult, error) {
	if err := s.access.Schema(ctx, userID, schemaID); err != nil {
		return nil, err
	}

	var executions []models.Execution
	var err error
	if runID != uuid.Nil {
		run, findErr := s.runRepo.FindRunByID(ctx, runID)
		if findErr != nil {
			return nil, findErr
		}
		if run == nil || run.SchemaID != schemaID {
			return nil, NotFound("run")
		}
		executions, err = s.execRepo.GetExecutionsByRunID(ctx, runID)
	} else {
		executions, err = s.execRepo.GetExecutionsBySchemaID(ctx, schemaID, maxSchemaExecutions)
	}
	if err != nil {
		return nil, fmt.Errorf("list executions: %w", err)
	}

	var totalMs int64
	var passed, failed int
	items := make([]ExecutionItem, 0, len(executions))
	for _, ex := range executions {
		if ex.Passed {
			passed++
		} else {
			failed++
		}
		totalMs += ex.ResponseMs

		item := ExecutionItem{
			ExecutionID:  ex.ID,
			RunID:        ex.RunID,
			TestCaseID:   ex.TestCaseID,
			ActualStatus: ex.ActualStatus,
			ResponseMs:   ex.ResponseMs,
			Passed:       ex.Passed,
			RanAt:        formatTime(ex.RanAt),
		}
		// Populate test case context if preloaded.
		if ex.TestCase.ID != uuid.Nil {
			item.Category = string(ex.TestCase.Category)
			item.ExpectedStatus = ex.TestCase.ExpectedStatus
			item.RuleID = ex.TestCase.RuleID
			item.Name = ex.TestCase.Name
			item.Expected = generator.ParseExpectation(ex.TestCase.ExpectationJSON, ex.TestCase.ExpectedStatus).Describe()
		}
		item.FailureReasons = []string{}
		if len(ex.FailureReasons) > 0 {
			_ = json.Unmarshal(ex.FailureReasons, &item.FailureReasons)
		}
		item.ResponseSnippet = ex.ResponseSnippet
		items = append(items, item)
	}

	var avgMs float64
	if len(executions) > 0 {
		avgMs = float64(totalMs) / float64(len(executions))
	}

	return &ExecutionListResult{
		SchemaID: schemaID,
		Summary: ExecutionSummary{
			Total:         len(executions),
			Passed:        passed,
			Failed:        failed,
			AvgResponseMs: avgMs,
		},
		Executions: items,
	}, nil
}
