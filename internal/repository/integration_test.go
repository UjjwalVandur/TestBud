package repository_test

// Integration tests against a real Postgres. They run when TEST_DATABASE_URL
// points at a server where the user may CREATE DATABASE, e.g.:
//
//	docker run -d -p 55432:5432 -e POSTGRES_PASSWORD=testbud -e POSTGRES_USER=testbud postgres:16-alpine
//	TEST_DATABASE_URL=postgres://testbud:testbud@localhost:55432/postgres?sslmode=disable go test ./internal/repository/
//
// Each test gets its own throwaway database.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/UjjwalVandur/TestBud/internal/apikey"
	"github.com/UjjwalVandur/TestBud/internal/database"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/repository"
)

// newEmptyDB creates a fresh database and returns a connection to it (no migrations applied).
func newEmptyDB(t *testing.T) *gorm.DB {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Postgres integration test")
	}

	admin, err := gorm.Open(postgres.Open(base), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatalf("connect admin db: %v", err)
	}
	name := "testbud_it_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		t.Fatalf("create database: %v", err)
	}

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	db, err := gorm.Open(postgres.Open(u.String()), &gorm.Config{Logger: gormlogger.Discard, TranslateError: true})
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		_ = admin.Exec(fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name)).Error
		if sqlDB, err := admin.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func newMigratedDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := newEmptyDB(t)
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func mustExec(t *testing.T, db *gorm.DB, sql string, args ...any) {
	t.Helper()
	if err := db.Exec(sql, args...).Error; err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// legacyGORMSchema is what GORM AutoMigrate produced before versioned migrations.
const legacyGORMSchema = `
CREATE TABLE users (id uuid PRIMARY KEY, email text NOT NULL, clerk_id text NOT NULL, created_at timestamptz NOT NULL, api_key text NOT NULL);
CREATE UNIQUE INDEX idx_users_api_key ON users (api_key);
CREATE UNIQUE INDEX idx_users_clerk_id ON users (clerk_id);
CREATE UNIQUE INDEX idx_users_email ON users (email);
CREATE TABLE schemas (id uuid PRIMARY KEY, project_id uuid NOT NULL, version text NOT NULL, raw_bytes bytea NOT NULL,
  schema_hash text NOT NULL, open_api_version text NOT NULL, uploaded_at timestamptz NOT NULL, uploaded_by uuid NOT NULL,
  CONSTRAINT fk_schemas_uploaded_by_user FOREIGN KEY (uploaded_by) REFERENCES users(id) ON DELETE RESTRICT);
CREATE INDEX idx_schemas_project_id ON schemas (project_id);
CREATE INDEX idx_schemas_schema_hash ON schemas (schema_hash);
CREATE TABLE endpoints (id uuid PRIMARY KEY, schema_id uuid NOT NULL, method text NOT NULL, path text NOT NULL, endpoint_hash text NOT NULL,
  auth_required boolean NOT NULL, parameters_json jsonb NOT NULL, request_schema_json jsonb NOT NULL, response_schema_json jsonb NOT NULL,
  CONSTRAINT fk_schemas_endpoints FOREIGN KEY (schema_id) REFERENCES schemas(id) ON DELETE CASCADE);
CREATE TABLE test_cases (id uuid PRIMARY KEY, endpoint_id uuid NOT NULL, category varchar(20) NOT NULL, payload_json jsonb NOT NULL,
  expected_status bigint NOT NULL, generated_at timestamptz NOT NULL,
  CONSTRAINT fk_endpoints_test_cases FOREIGN KEY (endpoint_id) REFERENCES endpoints(id) ON DELETE CASCADE);
CREATE TABLE executions (id uuid PRIMARY KEY, test_case_id uuid NOT NULL, actual_status bigint NOT NULL, response_ms bigint NOT NULL,
  passed boolean NOT NULL, ran_at timestamptz NOT NULL,
  CONSTRAINT fk_executions_test_case FOREIGN KEY (test_case_id) REFERENCES test_cases(id) ON DELETE CASCADE);
CREATE TABLE coverage_reports (id uuid PRIMARY KEY, schema_id uuid NOT NULL, endpoint_pct numeric(5,2) NOT NULL, category_json jsonb NOT NULL,
  generated_at timestamptz NOT NULL, CONSTRAINT fk_coverage_reports_schema FOREIGN KEY (schema_id) REFERENCES schemas(id) ON DELETE CASCADE);
CREATE UNIQUE INDEX idx_coverage_reports_schema_id ON coverage_reports (schema_id);
`

func TestMigrations_UpgradeLegacyGORMDatabase(t *testing.T) {
	db := newEmptyDB(t)
	mustExec(t, db, legacyGORMSchema)

	alice, mallory := uuid.New(), uuid.New()
	sharedProject := uuid.New()
	mustExec(t, db, `INSERT INTO users VALUES (?, 'alice@x.io', 'clerk_a', now(), 'tb_alice_legacy'), (?, 'mal@x.io', 'clerk_m', now(), 'tb_mal_legacy')`, alice, mallory)
	// Earlier deploys seeded the public demo key everywhere, including production.
	mustExec(t, db, `INSERT INTO users VALUES (?, 'demo@testbud.local', 'demo_clerk_id', now(), 'testbud-demo-key-2026')`, uuid.New())
	// Alice uploads first; Mallory later writes into Alice's project_id (pre-ownership bug).
	aliceSchema, malSchema := uuid.New(), uuid.New()
	mustExec(t, db, `INSERT INTO schemas VALUES (?, ?, '1', 'x', 'h1', '3.0.3', now() - interval '1 day', ?)`, aliceSchema, sharedProject, alice)
	mustExec(t, db, `INSERT INTO schemas VALUES (?, ?, '2', 'x', 'h2', '3.0.3', now(), ?)`, malSchema, sharedProject, mallory)

	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatalf("migrate legacy database: %v", err)
	}

	projects := repository.NewGormProjectRepository(db)
	if owner, _ := projects.ProjectOwner(context.Background(), sharedProject); owner != alice {
		t.Fatalf("shared project owner = %v, want earliest uploader alice", owner)
	}
	if owner, _ := projects.SchemaOwner(context.Background(), aliceSchema); owner != alice {
		t.Fatalf("alice schema owner = %v", owner)
	}
	if owner, _ := projects.SchemaOwner(context.Background(), malSchema); owner != mallory {
		t.Fatalf("mallory's schema must be split into mallory's own project, owner = %v", owner)
	}
	var malProject []uuid.UUID
	if err := db.Raw(`SELECT project_id FROM schemas WHERE id = ?`, malSchema).Scan(&malProject).Error; err != nil || len(malProject) != 1 {
		t.Fatalf("load mallory's project: %v", err)
	}
	if malProject[0] == sharedProject || malProject[0] == uuid.Nil {
		t.Fatalf("mallory's schema project = %v, must be a new project", malProject[0])
	}

	users := repository.NewGormUserRepository(db)
	if id, err := users.FindUserIDByAPIKey(context.Background(), "tb_alice_legacy"); err != nil || id != alice {
		t.Fatalf("legacy key lookup = %v, %v; want alice", id, err)
	}
	if id, _ := users.FindUserIDByAPIKey(context.Background(), "testbud-demo-key-2026"); id != uuid.Nil {
		t.Fatal("the public demo key must not survive the migration")
	}
	var plaintextColumns int64
	db.Raw(`SELECT count(*) FROM information_schema.columns WHERE table_name = 'users' AND column_name = 'api_key'`).Scan(&plaintextColumns)
	if plaintextColumns != 0 {
		t.Fatal("users.api_key plaintext column must be dropped")
	}

	// Re-running migrations is a no-op.
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}

func seedUser(t *testing.T, db *gorm.DB) uuid.UUID {
	t.Helper()
	u := models.User{Email: uuid.NewString() + "@x.io", ClerkID: uuid.NewString()}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func seedSchema(t *testing.T, db *gorm.DB, owner uuid.UUID) (projectID, schemaID, endpointID uuid.UUID) {
	t.Helper()
	p := models.Project{OwnerID: owner, Name: "p-" + uuid.NewString()[:6]}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	s := models.Schema{ProjectID: p.ID, Version: "1", RawBytes: []byte("x"), SchemaHash: "h", OpenAPIVersion: "3.0.3", UploadedBy: owner}
	eps := []models.Endpoint{{Method: "GET", Path: "/a", EndpointHash: "e", ParametersJSON: []byte(`[]`), RequestSchemaJSON: []byte(`{}`), ResponseSchemaJSON: []byte(`{}`)}}
	if err := repository.NewGormSchemaRepository(db).CreateSchema(context.Background(), &s, eps); err != nil {
		t.Fatal(err)
	}
	return p.ID, s.ID, eps[0].ID
}

func TestProjectRepository_OwnershipAndListing(t *testing.T) {
	db := newMigratedDB(t)
	ctx := context.Background()
	alice, bob := seedUser(t, db), seedUser(t, db)
	aliceProject, aliceSchema, aliceEndpoint := seedSchema(t, db, alice)
	seedSchema(t, db, bob)

	projects := repository.NewGormProjectRepository(db)
	for name, fn := range map[string]func(context.Context, uuid.UUID) (uuid.UUID, error){
		"project": projects.ProjectOwner, "schema": projects.SchemaOwner, "endpoint": projects.EndpointOwner,
	} {
		id := map[string]uuid.UUID{"project": aliceProject, "schema": aliceSchema, "endpoint": aliceEndpoint}[name]
		if owner, err := fn(ctx, id); err != nil || owner != alice {
			t.Errorf("%s owner = %v, %v; want alice", name, owner, err)
		}
		if owner, _ := fn(ctx, uuid.New()); owner != uuid.Nil {
			t.Errorf("%s owner of unknown id = %v, want Nil", name, owner)
		}
	}

	schemas := repository.NewGormSchemaRepository(db)
	list, err := schemas.ListSchemasForOwner(ctx, alice, uuid.Nil)
	if err != nil || len(list) != 1 || list[0].ID != aliceSchema {
		t.Fatalf("alice's schemas = %+v, %v; want only her schema", list, err)
	}
	counts, err := schemas.CountEndpointsBySchema(ctx, []uuid.UUID{aliceSchema})
	if err != nil || counts[aliceSchema] != 1 {
		t.Fatalf("endpoint counts = %v, %v", counts, err)
	}

	err = projects.CreateProject(ctx, &models.Project{OwnerID: alice, Name: strings.ToUpper("dup")})
	if err != nil {
		t.Fatal(err)
	}
	if err := projects.CreateProject(ctx, &models.Project{OwnerID: alice, Name: "Dup"}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("case-insensitive duplicate name: err = %v, want ErrDuplicate", err)
	}
	if err := projects.CreateProject(ctx, &models.Project{OwnerID: bob, Name: "dup"}); err != nil {
		t.Fatalf("other user may reuse the name: %v", err)
	}
}

func TestAPIKeys_HashedLookupAndRevoke(t *testing.T) {
	db := newMigratedDB(t)
	ctx := context.Background()
	user := seedUser(t, db)

	gen, err := apikey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	keys := repository.NewGormAPIKeyRepository(db)
	key := &models.APIKey{UserID: user, Name: "ci", Prefix: gen.DisplayPrefix, KeyHash: gen.Hash}
	if err := keys.CreateAPIKey(ctx, key); err != nil {
		t.Fatal(err)
	}

	var stored int64
	db.Raw(`SELECT count(*) FROM api_keys WHERE key_hash = ? OR prefix = ?`, gen.Plaintext, gen.Plaintext).Scan(&stored)
	if stored != 0 {
		t.Fatal("plaintext key must never be stored")
	}

	users := repository.NewGormUserRepository(db)
	if id, err := users.FindUserIDByAPIKey(ctx, gen.Plaintext); err != nil || id != user {
		t.Fatalf("lookup = %v, %v", id, err)
	}
	list, _ := keys.ListAPIKeys(ctx, user)
	if len(list) != 1 || list[0].LastUsedAt == nil {
		t.Fatalf("keys = %+v, want 1 key with last_used_at set", list)
	}

	if ok, _ := keys.RevokeAPIKey(ctx, uuid.New(), key.ID); ok {
		t.Fatal("another user must not be able to revoke the key")
	}
	if ok, err := keys.RevokeAPIKey(ctx, user, key.ID); err != nil || !ok {
		t.Fatalf("revoke = %v, %v", ok, err)
	}
	if id, _ := users.FindUserIDByAPIKey(ctx, gen.Plaintext); id != uuid.Nil {
		t.Fatal("revoked key must not authenticate")
	}
}

func TestUsers_CreateClerkUserIsIdempotent(t *testing.T) {
	db := newMigratedDB(t)
	users := repository.NewGormUserRepository(db)
	ctx := context.Background()

	a, err := users.CreateClerkUser(ctx, "clerk_1", "one@x.io")
	if err != nil {
		t.Fatal(err)
	}
	b, err := users.CreateClerkUser(ctx, "clerk_1", "one@x.io")
	if err != nil || a != b {
		t.Fatalf("second create = %v, %v; want existing %v", b, err, a)
	}
	if id, _ := users.FindUserIDByClerkID(ctx, "clerk_1"); id != a {
		t.Fatalf("FindUserIDByClerkID = %v, want %v", id, a)
	}
}

func TestRuns_OneRunningPerUserAndRecovery(t *testing.T) {
	db := newMigratedDB(t)
	ctx := context.Background()
	user := seedUser(t, db)
	_, schemaID, _ := seedSchema(t, db, user)
	runs := repository.NewGormRunRepository(db)

	first := &models.Run{SchemaID: schemaID, TriggeredBy: user, TargetURL: "https://a.example.com", Status: models.RunStatusRunning}
	if err := runs.CreateRun(ctx, first); err != nil {
		t.Fatal(err)
	}
	second := &models.Run{SchemaID: schemaID, TriggeredBy: user, TargetURL: "https://a.example.com", Status: models.RunStatusRunning}
	if err := runs.CreateRun(ctx, second); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("second concurrent run: err = %v, want ErrDuplicate", err)
	}
	if active, _ := runs.HasActiveRun(ctx, user); !active {
		t.Fatal("HasActiveRun = false, want true")
	}
	if owner, _ := repository.NewGormProjectRepository(db).RunOwner(ctx, first.ID); owner != user {
		t.Fatalf("run owner = %v", owner)
	}

	n, err := runs.FailInterruptedRuns(ctx, "restart")
	if err != nil || n != 1 {
		t.Fatalf("FailInterruptedRuns = %d, %v", n, err)
	}
	got, _ := runs.FindRunByID(ctx, first.ID)
	if got.Status != models.RunStatusFailed || got.Error != "restart" || got.FinishedAt == nil {
		t.Fatalf("recovered run = %+v", got)
	}
	if err := runs.CreateRun(ctx, second); err != nil {
		t.Fatalf("new run after recovery: %v", err)
	}

	// Retention removes old finished runs and cascades to their executions.
	tc := models.TestCase{EndpointID: mustEndpoint(t, db, schemaID), Category: models.CategoryPositive, PayloadJSON: []byte(`{}`), ExpectedStatus: 200}
	if err := db.Create(&tc).Error; err != nil {
		t.Fatal(err)
	}
	exec := models.Execution{RunID: &first.ID, TestCaseID: tc.ID, ActualStatus: 200, Passed: true}
	if err := repository.NewGormExecutionRepository(db).CreateExecution(ctx, &exec); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `UPDATE runs SET queued_at = now() - interval '100 days' WHERE id = ?`, first.ID)
	if n, err := runs.DeleteRunsBefore(ctx, time.Now().AddDate(0, 0, -90)); err != nil || n != 1 {
		t.Fatalf("DeleteRunsBefore = %d, %v", n, err)
	}
	var left int64
	db.Raw(`SELECT count(*) FROM executions WHERE id = ?`, exec.ID).Scan(&left)
	if left != 0 {
		t.Fatal("executions of a deleted run must be cascaded")
	}
}

func mustEndpoint(t *testing.T, db *gorm.DB, schemaID uuid.UUID) uuid.UUID {
	t.Helper()
	var ids []uuid.UUID
	if err := db.Raw(`SELECT id FROM endpoints WHERE schema_id = ? LIMIT 1`, schemaID).Scan(&ids).Error; err != nil || len(ids) != 1 {
		t.Fatalf("find endpoint: %v", err)
	}
	return ids[0]
}

func TestTargets_UniquePerProjectAndVerify(t *testing.T) {
	db := newMigratedDB(t)
	ctx := context.Background()
	user := seedUser(t, db)
	projectID, _, _ := seedSchema(t, db, user)
	targets := repository.NewGormTargetRepository(db)

	tgt := &models.TargetDomain{ProjectID: projectID, Host: "api.example.com", Token: "t"}
	if err := targets.CreateTarget(ctx, tgt); err != nil {
		t.Fatal(err)
	}
	if err := targets.CreateTarget(ctx, &models.TargetDomain{ProjectID: projectID, Host: "api.example.com", Token: "u"}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate host: err = %v, want ErrDuplicate", err)
	}
	if err := targets.MarkTargetVerified(ctx, tgt.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := targets.FindTarget(ctx, projectID, "api.example.com")
	if err != nil || got == nil || got.VerifiedAt == nil {
		t.Fatalf("FindTarget = %+v, %v", got, err)
	}
	if other, _ := targets.FindTargetByID(ctx, uuid.New(), tgt.ID); other != nil {
		t.Fatal("target must not be found through another project")
	}
}

func TestGeneratorV2Columns_RoundTrip(t *testing.T) {
	db := newMigratedDB(t)
	ctx := context.Background()
	user := seedUser(t, db)
	projectID, schemaID, endpointID := seedSchema(t, db, user)

	projects := repository.NewGormProjectRepository(db)
	if vars, err := projects.ProjectVariables(ctx, projectID); err != nil || len(vars) != 0 {
		t.Fatalf("default variables = %v, %v; want empty", vars, err)
	}
	if err := projects.UpdateProjectVariables(ctx, projectID, map[string]string{"petId": "42"}); err != nil {
		t.Fatal(err)
	}
	if vars, _ := projects.ProjectVariables(ctx, projectID); vars["petId"] != "42" {
		t.Fatalf("variables = %v", vars)
	}

	var version []int
	db.Raw(`SELECT generator_version FROM schemas WHERE id = ?`, schemaID).Scan(&version)
	if len(version) != 1 || version[0] != 1 {
		t.Fatalf("generator_version default = %v, want 1 (schemas created without it count as v1)", version)
	}

	tc := models.TestCase{
		EndpointID: endpointID, Category: models.CategoryNegative, RuleID: "NEG-MISSING-FIELD",
		Name: "Missing required body field `name`", CaseKey: "0123456789abcdef01234567",
		PayloadJSON: []byte(`{}`), ExpectationJSON: []byte(`{"status_classes":[4]}`), ExpectedStatus: 400,
	}
	if err := db.Create(&tc).Error; err != nil {
		t.Fatal(err)
	}
	run := &models.Run{SchemaID: schemaID, TriggeredBy: user, TargetURL: "https://a.example.com", Status: models.RunStatusRunning}
	runs := repository.NewGormRunRepository(db)
	if err := runs.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	exec := models.Execution{RunID: &run.ID, TestCaseID: tc.ID, ActualStatus: 500,
		FailureReasons: []byte(`["expected status 4xx, got 500"]`), ResponseSnippet: "boom"}
	if err := repository.NewGormExecutionRepository(db).CreateExecution(ctx, &exec); err != nil {
		t.Fatal(err)
	}
	run.Status, run.Skipped = models.RunStatusCompleted, 2
	if err := runs.FinishRun(ctx, run); err != nil {
		t.Fatal(err)
	}

	got, err := repository.NewGormExecutionRepository(db).GetExecutionsByRunID(ctx, run.ID)
	if err != nil || len(got) != 1 {
		t.Fatalf("executions = %v, %v", got, err)
	}
	if got[0].ResponseSnippet != "boom" || !strings.Contains(string(got[0].FailureReasons), "got 500") ||
		got[0].TestCase.RuleID != "NEG-MISSING-FIELD" || !strings.Contains(string(got[0].TestCase.ExpectationJSON), "status_classes") {
		t.Fatalf("round trip lost v2 fields: %+v", got[0])
	}
	if r, _ := runs.FindRunByID(ctx, run.ID); r.Skipped != 2 {
		t.Fatalf("run skipped = %d, want 2", r.Skipped)
	}
}

func TestFindByProjectAndHash_PrefersNewestGenerator(t *testing.T) {
	db := newMigratedDB(t)
	ctx := context.Background()
	user := seedUser(t, db)
	projectID, oldSchema, _ := seedSchema(t, db, user) // generator_version defaults to 1, hash "h"

	newer := models.Schema{ProjectID: projectID, Version: "2", RawBytes: []byte("x"), SchemaHash: "h",
		OpenAPIVersion: "3.0.3", UploadedBy: user, GeneratorVersion: 2}
	repo := repository.NewGormSchemaRepository(db)
	if err := repo.CreateSchema(ctx, &newer, nil); err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindByProjectAndHash(ctx, projectID, "h")
	if err != nil || got == nil || got.ID != newer.ID || got.ID == oldSchema {
		t.Fatalf("FindByProjectAndHash = %+v, %v; want the generator v2 schema", got, err)
	}
}

func TestRuns_QueuedLifecycleAndPaging(t *testing.T) {
	db := newMigratedDB(t)
	ctx := context.Background()
	user := seedUser(t, db)
	_, schemaID, _ := seedSchema(t, db, user)
	runs := repository.NewGormRunRepository(db)

	queued := &models.Run{SchemaID: schemaID, TriggeredBy: user, TargetURL: "https://a.example.com", Status: models.RunStatusQueued, PlannedTotal: 7}
	if err := runs.CreateRun(ctx, queued); err != nil {
		t.Fatal(err)
	}
	second := &models.Run{SchemaID: schemaID, TriggeredBy: user, TargetURL: "https://a.example.com", Status: models.RunStatusQueued}
	if err := runs.CreateRun(ctx, second); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("a queued run must block another active run: err = %v", err)
	}

	start := time.Now().UTC().Add(time.Second)
	if err := runs.MarkRunStarted(ctx, queued.ID, start); err != nil {
		t.Fatal(err)
	}
	if err := runs.UpdateRunProgress(ctx, queued.ID, 3, 1, 2); err != nil {
		t.Fatal(err)
	}
	got, _ := runs.FindRunByID(ctx, queued.ID)
	if got.Status != models.RunStatusRunning || got.Total != 4 || got.Passed != 3 || got.Skipped != 2 || got.PlannedTotal != 7 {
		t.Fatalf("running run = %+v", got)
	}
	if !got.StartedAt.After(got.QueuedAt) {
		t.Fatalf("started_at %v must be after queued_at %v", got.StartedAt, got.QueuedAt)
	}

	if n, err := runs.FailInterruptedRuns(ctx, "restart"); err != nil || n != 1 {
		t.Fatalf("FailInterruptedRuns = %d, %v", n, err)
	}
	if err := runs.UpdateRunProgress(ctx, queued.ID, 9, 9, 9); err != nil {
		t.Fatal(err)
	}
	if got, _ := runs.FindRunByID(ctx, queued.ID); got.Total != 4 {
		t.Fatal("progress updates must not touch finished runs")
	}

	// Paging: newest first, cursor on queued_at.
	for i := 0; i < 3; i++ {
		r := &models.Run{SchemaID: schemaID, TriggeredBy: user, TargetURL: "https://a.example.com", Status: models.RunStatusCompleted,
			QueuedAt: time.Now().UTC().Add(time.Duration(i+2) * time.Minute)}
		if err := runs.CreateRun(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	page1, err := runs.ListRunsBySchema(ctx, schemaID, nil, 2)
	if err != nil || len(page1) != 2 || !page1[0].QueuedAt.After(page1[1].QueuedAt) {
		t.Fatalf("page1 = %+v, %v", page1, err)
	}
	page2, err := runs.ListRunsBySchema(ctx, schemaID, &page1[1].QueuedAt, 10)
	if err != nil || len(page2) != 2 {
		t.Fatalf("page2 = %d runs, %v; want the remaining 2", len(page2), err)
	}
}
