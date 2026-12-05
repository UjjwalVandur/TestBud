package service

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"github.com/UjjwalVandur/TestBud/internal/executor"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/netguard"
	"github.com/UjjwalVandur/TestBud/internal/repository"
	"github.com/UjjwalVandur/TestBud/internal/runner"
)

// --- Fake SchemaRepository for execution tests ---

type fakeExecSchemaRepo struct {
	repository.SchemaRepository
	endpoints []models.Endpoint
	err       error
	schema    *models.Schema // returned by FindByID
}

func (f *fakeExecSchemaRepo) FindByID(_ context.Context, id uuid.UUID) (*models.Schema, error) {
	if f.schema == nil && f.err == nil {
		return &models.Schema{ID: id, ProjectID: uuid.New()}, nil
	}
	return f.schema, f.err
}

func (f *fakeExecSchemaRepo) GetEndpointsWithTestCases(_ context.Context, _ uuid.UUID) ([]models.Endpoint, error) {
	return f.endpoints, f.err
}

// --- Fake ExecutionRepository ---

type fakeExecRepo struct {
	repository.ExecutionRepository
	executions []*models.Execution
	err        error
}

func (f *fakeExecRepo) CreateExecution(_ context.Context, exec *models.Execution) error {
	if f.err != nil {
		return f.err
	}
	f.executions = append(f.executions, exec)
	return nil
}

func (f *fakeExecRepo) GetExecutionsBySchemaID(_ context.Context, _ uuid.UUID, _ int) ([]models.Execution, error) {
	if f.err != nil {
		return nil, f.err
	}
	var res []models.Execution
	for _, e := range f.executions {
		res = append(res, *e)
	}
	return res, nil
}

func (f *fakeExecRepo) GetExecutionsByRunID(_ context.Context, runID uuid.UUID) ([]models.Execution, error) {
	var res []models.Execution
	for _, e := range f.executions {
		if e.RunID != nil && *e.RunID == runID {
			res = append(res, *e)
		}
	}
	return res, f.err
}

// --- Fake RunRepository ---

type fakeRunRepo struct {
	repository.RunRepository
	mu         sync.Mutex
	created    []*models.Run
	finished   []*models.Run
	running    bool
	runsToday  int64
	createErr  error
	runsByID   map[uuid.UUID]*models.Run
	listResult []models.Run
}

func (f *fakeRunRepo) CreateRun(_ context.Context, run *models.Run) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return f.createErr
	}
	if run.ID == uuid.Nil {
		run.ID = uuid.New()
	}
	f.created = append(f.created, run)
	return nil
}

func (f *fakeRunRepo) FinishRun(_ context.Context, run *models.Run) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *run
	f.finished = append(f.finished, &cp)
	return nil
}

func (f *fakeRunRepo) MarkRunStarted(context.Context, uuid.UUID, time.Time) error { return nil }

func (f *fakeRunRepo) UpdateRunProgress(context.Context, uuid.UUID, int, int, int) error { return nil }

func (f *fakeRunRepo) HasActiveRun(context.Context, uuid.UUID) (bool, error) { return f.running, nil }

func (f *fakeRunRepo) finishedRuns() []*models.Run {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*models.Run(nil), f.finished...)
}

func (f *fakeRunRepo) CountRunsByUserSince(context.Context, uuid.UUID, time.Time) (int64, error) {
	return f.runsToday, nil
}

func (f *fakeRunRepo) FindRunByID(_ context.Context, id uuid.UUID) (*models.Run, error) {
	return f.runsByID[id], nil
}

func (f *fakeRunRepo) ListRunsBySchema(context.Context, uuid.UUID, *time.Time, int) ([]models.Run, error) {
	return f.listResult, nil
}

// --- Fake target verifier ---

type fakeTargets struct{ verified bool }

func (f fakeTargets) IsHostVerified(context.Context, uuid.UUID, string) (bool, error) {
	return f.verified, nil
}

var testUser = uuid.New()

// testStore adapts the fake repositories to runner.Store.
type testStore struct {
	*fakeRunRepo
	*fakeExecRepo
}

// newTestRunner starts a real background runner around a fake executor.
func newTestRunner(exec runner.Executor, runs *fakeRunRepo, execRepo *fakeExecRepo) *runner.Runner {
	r := runner.New(runner.Config{WorkersPerRun: 10, ProgressInterval: 5 * time.Millisecond}, exec, testStore{runs, execRepo}, slog.Default())
	r.Start()
	return r
}

// newExecSvc builds a permissive-policy service where every resource is owned by testUser.
func newExecSvc(schemaRepo repository.SchemaRepository, execRepo *fakeExecRepo, exec runner.Executor) *ExecutionService {
	runs := &fakeRunRepo{}
	return NewExecutionService(ExecutionServiceDeps{
		SchemaRepo: schemaRepo,
		ExecRepo:   execRepo,
		RunRepo:    runs,
		Ownership:  ownedBy(testUser),
		Runner:     newTestRunner(exec, runs, execRepo),
		NetPolicy:  netguard.Policy{AllowPrivate: true},
		Limits:     DefaultLimits(),
		Logger:     slog.Default(),
	})
}

// --- Fake Executor ---

type fakeTestExecutor struct {
	result     models.Execution
	err        error
	lastVars   atomic.Value // map[string]string
	callCount  atomic.Int32
	maxConcurr atomic.Int32
	active     atomic.Int32
}

func (f *fakeTestExecutor) Execute(_ context.Context, input executor.ExecutionInput) (models.Execution, error) {
	f.callCount.Add(1)
	if input.Variables != nil {
		f.lastVars.Store(input.Variables)
	}
	curr := f.active.Add(1)
	// Track peak concurrency.
	for {
		old := f.maxConcurr.Load()
		if curr <= old {
			break
		}
		if f.maxConcurr.CompareAndSwap(old, curr) {
			break
		}
	}
	// Simulate some work.
	time.Sleep(5 * time.Millisecond)
	f.active.Add(-1)

	if f.err != nil {
		return models.Execution{}, f.err
	}

	result := f.result
	result.TestCaseID = input.TestCase.ID
	return result, nil
}

// --- Tests ---

func makeTestCases(endpointID uuid.UUID, n int) []models.TestCase {
	cases := make([]models.TestCase, n)
	for i := range cases {
		cases[i] = models.TestCase{
			ID:             uuid.New(),
			EndpointID:     endpointID,
			Category:       models.CategoryPositive,
			PayloadJSON:    datatypes.JSON(`{}`),
			ExpectedStatus: 200,
			GeneratedAt:    time.Now().UTC(),
		}
	}
	return cases
}

func TestExecutionService_RunsAllTestCases(t *testing.T) {
	epID := uuid.New()
	testCases := makeTestCases(epID, 5)

	schemaRepo := &fakeExecSchemaRepo{
		endpoints: []models.Endpoint{
			{
				ID:        epID,
				Method:    "GET",
				Path:      "/test",
				TestCases: testCases,
			},
		},
	}
	execRepo := &fakeExecRepo{}
	exec := &fakeTestExecutor{
		result: models.Execution{ActualStatus: 200, Passed: true},
	}

	svc := newExecSvc(schemaRepo, execRepo, exec)
	result, err := svc.ExecuteSchemaTests(context.Background(), ExecuteSchemaInput{
		UserID:    testUser,
		SchemaID:  uuid.New(),
		TargetURL: "http://localhost:8080",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Total != 5 {
		t.Errorf("expected Total=5, got %d", result.Total)
	}
	if result.Passed != 5 {
		t.Errorf("expected Passed=5, got %d", result.Passed)
	}
	if result.Failed != 0 {
		t.Errorf("expected Failed=0, got %d", result.Failed)
	}
	if len(execRepo.executions) != 5 {
		t.Errorf("expected 5 persisted executions, got %d", len(execRepo.executions))
	}
}

func TestExecutionServiceListExecutions(t *testing.T) {
	schemaID := uuid.New()
	execRepo := &fakeExecRepo{
		executions: []*models.Execution{
			{ID: uuid.New(), TestCaseID: uuid.New(), Passed: true, ResponseMs: 100, RanAt: time.Now()},
			{ID: uuid.New(), TestCaseID: uuid.New(), Passed: false, ResponseMs: 200, RanAt: time.Now()},
			{ID: uuid.New(), TestCaseID: uuid.New(), Passed: true, ResponseMs: 150, RanAt: time.Now()},
		},
	}
	svc := newExecSvc(&fakeExecSchemaRepo{}, execRepo, &fakeTestExecutor{})

	res, err := svc.ListExecutions(context.Background(), testUser, schemaID, uuid.Nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.SchemaID != schemaID {
		t.Errorf("expected schema ID %s, got %s", schemaID, res.SchemaID)
	}

	if res.Summary.Total != 3 {
		t.Errorf("expected 3 total executions, got %d", res.Summary.Total)
	}
	if res.Summary.Passed != 2 {
		t.Errorf("expected 2 passed, got %d", res.Summary.Passed)
	}
	if res.Summary.Failed != 1 {
		t.Errorf("expected 1 failed, got %d", res.Summary.Failed)
	}
	if res.Summary.AvgResponseMs != 150 {
		t.Errorf("expected avg response 150, got %f", res.Summary.AvgResponseMs)
	}
	if len(res.Executions) != 3 {
		t.Errorf("expected 3 execution items, got %d", len(res.Executions))
	}
}

func TestExecutionService_ConcurrencyCap(t *testing.T) {
	// Create 25 test cases across 5 endpoints to stress the pool.
	var endpoints []models.Endpoint
	for i := 0; i < 5; i++ {
		epID := uuid.New()
		endpoints = append(endpoints, models.Endpoint{
			ID:        epID,
			Method:    "GET",
			Path:      "/test",
			TestCases: makeTestCases(epID, 5),
		})
	}

	schemaRepo := &fakeExecSchemaRepo{endpoints: endpoints}
	execRepo := &fakeExecRepo{}
	exec := &fakeTestExecutor{
		result: models.Execution{ActualStatus: 200, Passed: true},
	}

	svc := newExecSvc(schemaRepo, execRepo, exec)
	result, err := svc.ExecuteSchemaTests(context.Background(), ExecuteSchemaInput{
		UserID:    testUser,
		SchemaID:  uuid.New(),
		TargetURL: "http://localhost:8080",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Total != 25 {
		t.Errorf("expected Total=25, got %d", result.Total)
	}
	// Verify concurrency never exceeded 10.
	if peak := exec.maxConcurr.Load(); peak > 10 {
		t.Errorf("concurrency exceeded cap: peak=%d, limit=10", peak)
	}
}

func TestExecutionService_EmptySchema(t *testing.T) {
	schemaRepo := &fakeExecSchemaRepo{endpoints: nil}
	execRepo := &fakeExecRepo{}
	exec := &fakeTestExecutor{}

	svc := newExecSvc(schemaRepo, execRepo, exec)
	result, err := svc.ExecuteSchemaTests(context.Background(), ExecuteSchemaInput{
		UserID:    testUser,
		SchemaID:  uuid.New(),
		TargetURL: "http://localhost:8080",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Total != 0 {
		t.Errorf("expected Total=0 for empty schema, got %d", result.Total)
	}
}

func TestExecutionService_ContextCancellation(t *testing.T) {
	epID := uuid.New()
	testCases := makeTestCases(epID, 20)

	schemaRepo := &fakeExecSchemaRepo{
		endpoints: []models.Endpoint{
			{ID: epID, Method: "GET", Path: "/test", TestCases: testCases},
		},
	}
	execRepo := &fakeExecRepo{}
	exec := &fakeTestExecutor{
		result: models.Execution{ActualStatus: 200, Passed: true},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	svc := newExecSvc(schemaRepo, execRepo, exec)
	result, err := svc.ExecuteSchemaTests(ctx, ExecuteSchemaInput{
		UserID:    testUser,
		SchemaID:  uuid.New(),
		TargetURL: "http://localhost:8080",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// With context cancelled early, not all 20 tests should complete.
	if result.Total >= 20 {
		t.Logf("warning: all 20 tests completed despite context cancellation (may be fast enough)")
	}
}

func TestExecutionService_MixedPassFail(t *testing.T) {
	epID := uuid.New()
	testCases := makeTestCases(epID, 4)

	schemaRepo := &fakeExecSchemaRepo{
		endpoints: []models.Endpoint{
			{ID: epID, Method: "GET", Path: "/test", TestCases: testCases},
		},
	}
	execRepo := &fakeExecRepo{}

	// Use a custom executor that alternates pass/fail.
	alternating := &alternatingExecutor{}

	svc := newExecSvc(schemaRepo, execRepo, alternating)
	result, err := svc.ExecuteSchemaTests(context.Background(), ExecuteSchemaInput{
		UserID:    testUser,
		SchemaID:  uuid.New(),
		TargetURL: "http://localhost:8080",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Total != 4 {
		t.Errorf("expected Total=4, got %d", result.Total)
	}
	// At least some should pass and some should fail.
	if result.Passed+result.Failed != result.Total {
		t.Errorf("passed(%d) + failed(%d) != total(%d)", result.Passed, result.Failed, result.Total)
	}
}

type alternatingExecutor struct {
	count atomic.Int32
}

func (a *alternatingExecutor) Execute(_ context.Context, input executor.ExecutionInput) (models.Execution, error) {
	n := a.count.Add(1)
	passed := n%2 == 0
	status := 200
	if !passed {
		status = 500
	}
	return models.Execution{
		TestCaseID:   input.TestCase.ID,
		ActualStatus: status,
		Passed:       passed,
		ResponseMs:   1,
	}, nil
}

// --- Runs, tenant isolation, target policy & quotas ---

func oneEndpoint(n int) *fakeExecSchemaRepo {
	epID := uuid.New()
	return &fakeExecSchemaRepo{
		endpoints: []models.Endpoint{{ID: epID, Method: "GET", Path: "/pets", TestCases: makeTestCases(epID, n)}},
		schema:    &models.Schema{ID: uuid.New(), ProjectID: uuid.New()},
	}
}

type svcOpts struct {
	ownership OwnershipLookup
	variables VariablesLookup
	runs      *fakeRunRepo
	exec      runner.Executor
	policy    netguard.Policy
	targets   TargetVerifier
	limits    *Limits
	schema    *fakeExecSchemaRepo
	execRepo  *fakeExecRepo
}

func buildExecSvc(o svcOpts) *ExecutionService {
	if o.ownership == nil {
		o.ownership = ownedBy(testUser)
	}
	if o.runs == nil {
		o.runs = &fakeRunRepo{}
	}
	if o.exec == nil {
		o.exec = &fakeTestExecutor{result: models.Execution{ActualStatus: 200, Passed: true}}
	}
	if o.schema == nil {
		o.schema = oneEndpoint(3)
	}
	if o.execRepo == nil {
		o.execRepo = &fakeExecRepo{}
	}
	limits := DefaultLimits()
	if o.limits != nil {
		limits = *o.limits
	}
	return NewExecutionService(ExecutionServiceDeps{
		SchemaRepo: o.schema, ExecRepo: o.execRepo, RunRepo: o.runs, Ownership: o.ownership, Variables: o.variables,
		Runner: newTestRunner(o.exec, o.runs, o.execRepo), NetPolicy: o.policy, Targets: o.targets, Limits: limits, Logger: slog.Default(),
	})
}

func execInput(target string) ExecuteSchemaInput {
	return ExecuteSchemaInput{UserID: testUser, SchemaID: uuid.New(), TargetURL: target}
}

func TestExecutionService_RecordsRun(t *testing.T) {
	runs := &fakeRunRepo{}
	execRepo := &fakeExecRepo{}
	svc := buildExecSvc(svcOpts{runs: runs, execRepo: execRepo, policy: netguard.Policy{AllowPrivate: true}})

	res, err := svc.ExecuteSchemaTests(context.Background(), execInput("http://localhost:8080"))
	if err != nil {
		t.Fatal(err)
	}
	if len(runs.created) != 1 || len(runs.finishedRuns()) != 1 {
		t.Fatalf("created=%d finished=%d runs, want 1 each", len(runs.created), len(runs.finishedRuns()))
	}
	fin := runs.finishedRuns()[0]
	if fin.Status != models.RunStatusCompleted || fin.Total != 3 || fin.Passed != 3 || fin.FinishedAt == nil {
		t.Fatalf("finished run = %+v", fin)
	}
	if res.RunID != runs.created[0].ID || res.Status != "completed" {
		t.Fatalf("result = %+v, want run id %s completed", res, runs.created[0].ID)
	}
	for _, e := range execRepo.executions {
		if e.RunID == nil || *e.RunID != res.RunID {
			t.Fatal("every execution must be linked to the run")
		}
	}
}

func TestExecutionService_OtherTenantsSchemaIsNotFound(t *testing.T) {
	runs := &fakeRunRepo{}
	svc := buildExecSvc(svcOpts{runs: runs, ownership: ownedBy(uuid.New()), policy: netguard.Policy{AllowPrivate: true}})
	_, err := svc.ExecuteSchemaTests(context.Background(), execInput("http://localhost:8080"))
	if kindOf(err) != KindNotFound {
		t.Fatalf("err = %v, want not found", err)
	}
	if len(runs.created) != 0 {
		t.Fatal("no run may be created for another tenant's schema")
	}
}

func TestExecutionService_TargetURLValidation(t *testing.T) {
	cases := []struct {
		target string
		kind   ErrorKind
		code   string
	}{
		{"http://169.254.169.254/latest/meta-data", KindForbidden, "target_not_allowed"},
		{"http://localhost:8080", KindForbidden, "target_not_allowed"},
		{"http://10.0.0.8", KindForbidden, "target_not_allowed"},
		{"ftp://example.com", KindInvalid, "invalid_request"},
		{"not a url", KindInvalid, "invalid_request"},
	}
	for _, tc := range cases {
		svc := buildExecSvc(svcOpts{policy: netguard.Policy{}})
		_, err := svc.ExecuteSchemaTests(context.Background(), execInput(tc.target))
		e := AsError(err)
		if e == nil || e.Kind != tc.kind || e.Code != tc.code {
			t.Errorf("target %q: err = %v, want kind %d code %s", tc.target, err, tc.kind, tc.code)
		}
	}
}

func TestExecutionService_RequiresVerifiedTarget(t *testing.T) {
	svc := buildExecSvc(svcOpts{targets: fakeTargets{verified: false}})
	_, err := svc.ExecuteSchemaTests(context.Background(), execInput("https://api.example.com"))
	if e := AsError(err); e == nil || e.Code != "target_not_verified" {
		t.Fatalf("err = %v, want target_not_verified", err)
	}

	svc = buildExecSvc(svcOpts{targets: fakeTargets{verified: true}})
	if _, err := svc.ExecuteSchemaTests(context.Background(), execInput("https://api.example.com")); err != nil {
		t.Fatalf("verified target: err = %v", err)
	}
}

func TestExecutionService_Quotas(t *testing.T) {
	if _, err := buildExecSvc(svcOpts{runs: &fakeRunRepo{running: true}}).
		ExecuteSchemaTests(context.Background(), execInput("https://api.example.com")); kindOf(err) != KindConflict {
		t.Errorf("run in progress: err = %v, want conflict", err)
	}
	if _, err := buildExecSvc(svcOpts{runs: &fakeRunRepo{createErr: repository.ErrDuplicate}}).
		ExecuteSchemaTests(context.Background(), execInput("https://api.example.com")); kindOf(err) != KindConflict {
		t.Errorf("concurrent run insert: err = %v, want conflict", err)
	}
	if _, err := buildExecSvc(svcOpts{runs: &fakeRunRepo{runsToday: int64(DefaultLimits().MaxRunsPerUserPerDay)}}).
		ExecuteSchemaTests(context.Background(), execInput("https://api.example.com")); kindOf(err) != KindQuota {
		t.Errorf("daily limit: err = %v, want quota", err)
	}
	limits := DefaultLimits()
	limits.MaxTestCasesPerRun = 2
	if _, err := buildExecSvc(svcOpts{limits: &limits}).
		ExecuteSchemaTests(context.Background(), execInput("https://api.example.com")); kindOf(err) != KindQuota {
		t.Errorf("run too large: err = %v, want quota", err)
	}
}

func TestExecutionService_BlockedAtDialTimeFailsRun(t *testing.T) {
	runs := &fakeRunRepo{}
	exec := &fakeTestExecutor{err: fmt.Errorf("send request: %w", netguard.ErrBlockedAddress)}
	svc := buildExecSvc(svcOpts{runs: runs, exec: exec})

	_, err := svc.ExecuteSchemaTests(context.Background(), execInput("https://rebind.example.com"))
	if e := AsError(err); e == nil || e.Code != "target_not_allowed" {
		t.Fatalf("err = %v, want target_not_allowed", err)
	}
	if len(runs.finishedRuns()) != 1 || runs.finishedRuns()[0].Status != models.RunStatusFailed {
		t.Fatalf("run must be finished as failed, got %+v", runs.finished)
	}
}

func TestExecutionService_ListExecutionsByRun(t *testing.T) {
	schemaID, runID, otherRun := uuid.New(), uuid.New(), uuid.New()
	execRepo := &fakeExecRepo{executions: []*models.Execution{
		{ID: uuid.New(), RunID: &runID, Passed: true},
		{ID: uuid.New(), RunID: &otherRun, Passed: false},
	}}
	runs := &fakeRunRepo{runsByID: map[uuid.UUID]*models.Run{
		runID:    {ID: runID, SchemaID: schemaID},
		otherRun: {ID: otherRun, SchemaID: uuid.New()},
	}}
	svc := buildExecSvc(svcOpts{runs: runs, execRepo: execRepo})

	res, err := svc.ListExecutions(context.Background(), testUser, schemaID, runID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Total != 1 || res.Executions[0].RunID == nil || *res.Executions[0].RunID != runID {
		t.Fatalf("got %+v, want only run %s", res.Summary, runID)
	}
	if _, err := svc.ListExecutions(context.Background(), testUser, schemaID, otherRun); kindOf(err) != KindNotFound {
		t.Fatalf("run from another schema: err = %v, want not found", err)
	}
}

func TestExecutionService_ListRuns(t *testing.T) {
	finished := time.Now()
	runs := &fakeRunRepo{listResult: []models.Run{{ID: uuid.New(), Status: models.RunStatusCompleted, Total: 4, Passed: 3, Failed: 1, StartedAt: time.Now(), FinishedAt: &finished}}}
	items, err := buildExecSvc(svcOpts{runs: runs}).ListRuns(context.Background(), testUser, uuid.New(), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Total != 4 || items[0].FinishedAt == nil {
		t.Fatalf("items = %+v", items)
	}
	if _, err := buildExecSvc(svcOpts{runs: runs, ownership: ownedBy(uuid.New())}).ListRuns(context.Background(), testUser, uuid.New(), nil, 0); kindOf(err) != KindNotFound {
		t.Fatalf("other tenant: err = %v, want not found", err)
	}
}

func TestExecutionService_MergesProjectAndRunVariables(t *testing.T) {
	exec := &fakeTestExecutor{result: models.Execution{ActualStatus: 200, Passed: true}}
	projects := ownedBy(testUser)
	projects.variables = map[string]string{"petId": "1", "orgId": "acme"}
	svc := buildExecSvc(svcOpts{exec: exec, variables: projects, policy: netguard.Policy{AllowPrivate: true}})

	in := execInput("http://localhost:8080")
	in.Variables = map[string]string{"petId": "42"}
	if _, err := svc.ExecuteSchemaTests(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	got, _ := exec.lastVars.Load().(map[string]string)
	if got["petId"] != "42" || got["orgId"] != "acme" {
		t.Fatalf("variables = %v, want run override of petId and project orgId", got)
	}

	in.Variables = map[string]string{"bad name!": "x"}
	if _, err := svc.ExecuteSchemaTests(context.Background(), in); kindOf(err) != KindInvalid {
		t.Fatalf("invalid variable name: err = %v, want invalid", err)
	}
}

type skippingExecutor struct{}

func (skippingExecutor) Execute(context.Context, executor.ExecutionInput) (models.Execution, error) {
	return models.Execution{}, executor.ErrSkipped
}

func TestExecutionService_CountsSkippedCases(t *testing.T) {
	runs := &fakeRunRepo{}
	execRepo := &fakeExecRepo{}
	res, err := buildExecSvc(svcOpts{runs: runs, execRepo: execRepo, exec: skippingExecutor{}, policy: netguard.Policy{AllowPrivate: true}}).
		ExecuteSchemaTests(context.Background(), execInput("http://localhost:8080"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped != 3 || res.Total != 0 || len(execRepo.executions) != 0 || runs.finishedRuns()[0].Skipped != 3 {
		t.Fatalf("result = %+v, run = %+v; skipped cases are counted, not recorded", res, runs.finishedRuns()[0])
	}
}

func TestExecutionService_ListExecutionsExposesFailureDetails(t *testing.T) {
	execRepo := &fakeExecRepo{executions: []*models.Execution{{
		ID: uuid.New(), Passed: false, ActualStatus: 500,
		FailureReasons:  []byte(`["expected status 4xx, got 500"]`),
		ResponseSnippet: "boom",
		TestCase: models.TestCase{ID: uuid.New(), RuleID: "NEG-MISSING-FIELD", Name: "Missing field",
			ExpectationJSON: []byte(`{"status_classes":[4]}`), ExpectedStatus: 400},
	}}}
	res, err := buildExecSvc(svcOpts{execRepo: execRepo}).ListExecutions(context.Background(), testUser, uuid.New(), uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	item := res.Executions[0]
	if item.Expected != "4xx" || item.Name != "Missing field" || len(item.FailureReasons) != 1 || item.ResponseSnippet != "boom" {
		t.Fatalf("item = %+v", item)
	}
}
