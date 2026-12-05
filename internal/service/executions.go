package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/executor"
	"github.com/UjjwalVandur/TestBud/internal/generator"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/netguard"
	"github.com/UjjwalVandur/TestBud/internal/repository"
)

const (
	maxConcurrentWorkers = 10
	maxRunsListed        = 50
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

// ExecutionRunResult summarises the outcome of a test execution run.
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

// TestExecutor is the interface the service uses to run individual test cases.
// Matches *executor.Executor but allows test doubles.
type TestExecutor interface {
	Execute(ctx context.Context, input executor.ExecutionInput) (models.Execution, error)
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
	Executor   TestExecutor
	// NetPolicy validates target URLs before a run starts (the executor's
	// dialer enforces the same policy at connect time).
	NetPolicy netguard.Policy
	// Targets, when non-nil, requires the target host to be a verified
	// target of the schema's project (strict target policy).
	Targets TargetVerifier
	Limits  Limits
	Logger  *slog.Logger
}

// ExecutionService orchestrates concurrent test execution.
type ExecutionService struct {
	schemaRepo repository.SchemaRepository
	execRepo   repository.ExecutionRepository
	runRepo    repository.RunRepository
	access     Access
	variables  VariablesLookup
	executor   TestExecutor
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
		executor:   deps.Executor,
		netPolicy:  deps.NetPolicy,
		targets:    deps.Targets,
		limits:     deps.Limits,
		logger:     logger,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

// ExecuteSchemaTests runs all test cases for the given schema concurrently as
// one Run, streaming each result to the database as it completes.
func (s *ExecutionService) ExecuteSchemaTests(ctx context.Context, input ExecuteSchemaInput) (ExecutionRunResult, error) {
	if err := s.access.Schema(ctx, input.UserID, input.SchemaID); err != nil {
		return ExecutionRunResult{}, err
	}

	targetURL, err := s.netPolicy.ValidateURL(input.TargetURL)
	if err != nil {
		if netguard.IsBlocked(err) {
			return ExecutionRunResult{}, Forbidden("target_not_allowed", "target URL points to a private or reserved address")
		}
		return ExecutionRunResult{}, Invalid("target_url: %s", err.Error())
	}

	if err := ValidateVariables(input.Variables); err != nil {
		return ExecutionRunResult{}, err
	}

	schema, err := s.schemaRepo.FindByID(ctx, input.SchemaID)
	if err != nil {
		return ExecutionRunResult{}, err
	}
	if schema == nil {
		return ExecutionRunResult{}, NotFound("schema")
	}

	// Project variables, overridden by per-run variables.
	variables := map[string]string{}
	if s.variables != nil {
		projectVars, err := s.variables.ProjectVariables(ctx, schema.ProjectID)
		if err != nil {
			return ExecutionRunResult{}, err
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
			return ExecutionRunResult{}, err
		}
		if !ok {
			return ExecutionRunResult{}, Forbidden("target_not_verified",
				fmt.Sprintf("target host %q is not verified for this project; add it as a project target and complete verification first", host))
		}
	}

	if err := s.checkRunQuota(ctx, input.UserID); err != nil {
		return ExecutionRunResult{}, err
	}

	endpoints, err := s.schemaRepo.GetEndpointsWithTestCases(ctx, input.SchemaID)
	if err != nil {
		return ExecutionRunResult{}, fmt.Errorf("load endpoints: %w", err)
	}

	type workItem struct {
		endpoint models.Endpoint
		testCase models.TestCase
	}
	var items []workItem
	for _, ep := range endpoints {
		for _, tc := range ep.TestCases {
			items = append(items, workItem{endpoint: ep, testCase: tc})
		}
	}
	if s.limits.MaxTestCasesPerRun > 0 && len(items) > s.limits.MaxTestCasesPerRun {
		return ExecutionRunResult{}, QuotaExceeded("run_too_large",
			fmt.Sprintf("schema has %d test cases; a run may execute at most %d", len(items), s.limits.MaxTestCasesPerRun))
	}

	run := &models.Run{
		SchemaID:    input.SchemaID,
		TriggeredBy: input.UserID,
		TargetURL:   targetURL.String(),
		Status:      models.RunStatusRunning,
		StartedAt:   s.now(),
	}
	if err := s.runRepo.CreateRun(ctx, run); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return ExecutionRunResult{}, Conflict("run_in_progress", "another run is already in progress for your account")
		}
		return ExecutionRunResult{}, err
	}

	// Results are persisted and the run is finalised even if the client
	// disconnects; cancellation still stops dispatching new requests.
	persistCtx := context.WithoutCancel(ctx)
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	var blocked atomic.Bool
	var skipped atomic.Int64
	sem := make(chan struct{}, maxConcurrentWorkers)
	resultsCh := make(chan models.Execution, maxConcurrentWorkers)

	// Dispatch workers in a separate goroutine so the collector below can
	// drain resultsCh concurrently — prevents deadlock when the channel fills.
	go func() {
		var wg sync.WaitGroup
		for _, item := range items {
			if runCtx.Err() != nil {
				break
			}
			wg.Add(1)
			sem <- struct{}{} // Acquire semaphore slot.
			go func(ep models.Endpoint, tc models.TestCase) {
				defer wg.Done()
				defer func() { <-sem }() // Release semaphore slot.

				if runCtx.Err() != nil {
					return
				}

				result, err := s.executor.Execute(runCtx, executor.ExecutionInput{
					TargetURL:      targetURL.String(),
					Endpoint:       ep,
					TestCase:       tc,
					AuthHeaders:    input.AuthHeaders,
					AltAuthHeaders: input.AltAuthHeaders,
					Variables:      variables,
				})
				if err != nil {
					if errors.Is(err, executor.ErrSkipped) {
						skipped.Add(1)
						return
					}
					if netguard.IsBlocked(err) {
						// Target resolved to a disallowed address: abort the whole run.
						blocked.Store(true)
						cancelRun()
						return
					}
					if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
						return // run cancelled; nothing to record
					}
					s.logger.Error("execute test case failed",
						"error", err,
						"run_id", run.ID,
						"test_case_id", tc.ID,
					)
					return
				}

				resultsCh <- result
			}(item.endpoint, item.testCase)
		}
		wg.Wait()
		close(resultsCh)
	}()

	// Collector: stream each result to the database as it arrives.
	var total, passed, failed int
	for result := range resultsCh {
		total++
		if result.Passed {
			passed++
		} else {
			failed++
		}

		result.RunID = &run.ID
		if err := s.execRepo.CreateExecution(persistCtx, &result); err != nil {
			s.logger.Error("persist execution failed",
				"error", err,
				"run_id", run.ID,
				"test_case_id", result.TestCaseID,
			)
		}
	}

	finished := s.now()
	run.Total, run.Passed, run.Failed, run.Skipped = total, passed, failed, int(skipped.Load())
	run.FinishedAt = &finished
	run.Status = models.RunStatusCompleted
	switch {
	case blocked.Load():
		run.Status = models.RunStatusFailed
		run.Error = "target resolved to a private or reserved address"
	case ctx.Err() != nil:
		run.Status = models.RunStatusFailed
		run.Error = "run cancelled before completion"
	}
	if err := s.runRepo.FinishRun(persistCtx, run); err != nil {
		s.logger.Error("finish run failed", "error", err, "run_id", run.ID)
	}

	if blocked.Load() {
		return ExecutionRunResult{}, Forbidden("target_not_allowed", "target resolved to a private or reserved address")
	}

	return ExecutionRunResult{
		RunID:    run.ID,
		SchemaID: input.SchemaID,
		Status:   string(run.Status),
		Total:    total,
		Passed:   passed,
		Failed:   failed,
		Skipped:  run.Skipped,
	}, nil
}

func (s *ExecutionService) checkRunQuota(ctx context.Context, userID uuid.UUID) error {
	running, err := s.runRepo.HasRunningRun(ctx, userID)
	if err != nil {
		return err
	}
	if running {
		return Conflict("run_in_progress", "another run is already in progress for your account")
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

// RunItem is a run in the dashboard run history.
type RunItem struct {
	RunID      uuid.UUID `json:"run_id"`
	SchemaID   uuid.UUID `json:"schema_id"`
	TargetURL  string    `json:"target_url"`
	Status     string    `json:"status"`
	Total      int       `json:"total"`
	Passed     int       `json:"passed"`
	Failed     int       `json:"failed"`
	Skipped    int       `json:"skipped"`
	Error      string    `json:"error,omitempty"`
	StartedAt  string    `json:"started_at"`
	FinishedAt *string   `json:"finished_at"`
}

// ListRuns returns the most recent runs for a schema.
func (s *ExecutionService) ListRuns(ctx context.Context, userID, schemaID uuid.UUID) ([]RunItem, error) {
	if err := s.access.Schema(ctx, userID, schemaID); err != nil {
		return nil, err
	}
	runs, err := s.runRepo.ListRunsBySchema(ctx, schemaID, maxRunsListed)
	if err != nil {
		return nil, err
	}
	items := make([]RunItem, 0, len(runs))
	for _, r := range runs {
		item := RunItem{
			RunID:     r.ID,
			SchemaID:  r.SchemaID,
			TargetURL: r.TargetURL,
			Status:    string(r.Status),
			Total:     r.Total,
			Passed:    r.Passed,
			Failed:    r.Failed,
			Skipped:   r.Skipped,
			Error:     r.Error,
			StartedAt: formatTime(r.StartedAt),
		}
		if r.FinishedAt != nil {
			f := formatTime(*r.FinishedAt)
			item.FinishedAt = &f
		}
		items = append(items, item)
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
		executions, err = s.execRepo.GetExecutionsBySchemaID(ctx, schemaID)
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
			RanAt:        ex.RanAt.UTC().Format("2006-01-02T15:04:05Z"),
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
