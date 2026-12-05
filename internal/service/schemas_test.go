package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/parser"
)

type fakeParser struct {
	parsed parser.ParsedSchema
	err    error
}

func (f fakeParser) Parse(context.Context, []byte) (parser.ParsedSchema, error) {
	return f.parsed, f.err
}

type fakeGenerator struct {
	cases   []models.TestCase
	err     error
	version int
}

func (f fakeGenerator) Version() int {
	if f.version == 0 {
		return 2
	}
	return f.version
}

func (f fakeGenerator) Generate(_ context.Context, _ models.Endpoint) ([]models.TestCase, error) {
	return f.cases, f.err
}

type fakeRepo struct {
	schema    *models.Schema
	endpoints []models.Endpoint
	err       error

	// findResult is returned by FindByProjectAndHash.
	findResult *models.Schema
	findErr    error

	// latestSchema is returned by FindLatestSchema.
	latestSchema *models.Schema
	latestErr    error

	// testCases is returned by GetTestCasesByEndpoint.
	testCases []models.TestCase
	casesErr  error

	// findByIDResult is returned by FindByID.
	findByIDResult *models.Schema
	findByIDErr    error

	// predecessorSchema is returned by FindPredecessorSchema.
	predecessorSchema *models.Schema
	predecessorErr    error

	// listResult is returned by ListSchemasForOwner
	listResult []models.Schema
	listErr    error

	// findByIDDetailsResult is returned by FindByIDWithDetails
	findByIDDetailsResult *models.Schema
	findByIDDetailsErr    error
}

func (f *fakeRepo) CreateSchema(_ context.Context, schema *models.Schema, endpoints []models.Endpoint) error {
	if f.err != nil {
		return f.err
	}
	f.schema = schema
	f.endpoints = endpoints
	return nil
}

func (f *fakeRepo) FindByProjectAndHash(_ context.Context, _ uuid.UUID, _ string) (*models.Schema, error) {
	return f.findResult, f.findErr
}

func (f *fakeRepo) FindByID(_ context.Context, _ uuid.UUID) (*models.Schema, error) {
	return f.findByIDResult, f.findByIDErr
}

func (f *fakeRepo) FindLatestSchema(_ context.Context, _ uuid.UUID) (*models.Schema, error) {
	return f.latestSchema, f.latestErr
}

func (f *fakeRepo) FindPredecessorSchema(_ context.Context, _ uuid.UUID, _ time.Time) (*models.Schema, error) {
	return f.predecessorSchema, f.predecessorErr
}

func (f *fakeRepo) GetTestCasesByEndpoint(_ context.Context, _ uuid.UUID) ([]models.TestCase, error) {
	return f.testCases, f.casesErr
}

func (f *fakeRepo) GetEndpointsWithTestCases(_ context.Context, _ uuid.UUID) ([]models.Endpoint, error) {
	return f.endpoints, nil
}

func (f *fakeRepo) ListSchemasForOwner(_ context.Context, _ uuid.UUID, _ uuid.UUID) ([]models.Schema, error) {
	return f.listResult, f.listErr
}

// CountEndpointsBySchema reports len(f.endpoints) for every requested schema.
func (f *fakeRepo) CountEndpointsBySchema(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	for _, id := range ids {
		out[id] = len(f.endpoints)
	}
	return out, nil
}

func (f *fakeRepo) FindByIDWithDetails(_ context.Context, _ uuid.UUID) (*models.Schema, error) {
	return f.findByIDDetailsResult, f.findByIDDetailsErr
}

func TestSchemaServiceUploadSchema(t *testing.T) {
	projectID := uuid.New()
	uploadedBy := uuid.New()

	tests := []struct {
		name    string
		input   UploadSchemaInput
		parser  fakeParser
		repoErr error
		wantErr bool
	}{
		{
			name: "valid schema is persisted",
			input: UploadSchemaInput{
				ProjectID:  projectID,
				Version:    "1.0.0",
				UploadedBy: uploadedBy,
				RawBytes:   []byte(`{"openapi":"3.0.3"}`),
			},
			parser: fakeParser{
				parsed: parser.ParsedSchema{
					OpenAPIVersion: "3.0.3",
					SchemaHash:     "hash",
					Endpoints: []parser.Endpoint{
						{
							Method:             "GET",
							Path:               "/pets",
							EndpointHash:       "endpoint-hash",
							ParametersJSON:     json.RawMessage(`[]`),
							RequestSchemaJSON:  json.RawMessage(`{}`),
							ResponseSchemaJSON: json.RawMessage(`{"200":{"description":"ok"}}`),
						},
					},
				},
			},
		},
		{
			name: "parser error bubbles up",
			input: UploadSchemaInput{
				ProjectID:  projectID,
				Version:    "1.0.0",
				UploadedBy: uploadedBy,
				RawBytes:   []byte(`bad`),
			},
			parser:  fakeParser{err: errors.New("parse failed")},
			wantErr: true,
		},
		{
			name: "missing project id fails",
			input: UploadSchemaInput{
				Version:    "1.0.0",
				UploadedBy: uploadedBy,
				RawBytes:   []byte(`{}`),
			},
			parser:  fakeParser{},
			wantErr: true,
		},
		{
			name: "missing uploaded_by fails",
			input: UploadSchemaInput{
				ProjectID: projectID,
				Version:   "1.0.0",
				RawBytes:  []byte(`{}`),
			},
			parser:  fakeParser{},
			wantErr: true,
		},
		{
			name: "missing version fails",
			input: UploadSchemaInput{
				ProjectID:  projectID,
				UploadedBy: uploadedBy,
				RawBytes:   []byte(`{}`),
			},
			parser:  fakeParser{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{err: tt.repoErr}
			gen := &fakeGenerator{cases: []models.TestCase{{Category: models.CategoryPositive}}}
			svc := NewSchemaService(tt.parser, repo, ownedBy(uploadedBy), gen, DefaultLimits())

			got, err := svc.UploadSchema(context.Background(), tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("UploadSchema() error = %v", err)
			}
			if got.SchemaHash != tt.parser.parsed.SchemaHash {
				t.Fatalf("SchemaHash = %q, want %q", got.SchemaHash, tt.parser.parsed.SchemaHash)
			}
			if got.EndpointCount != len(tt.parser.parsed.Endpoints) {
				t.Fatalf("EndpointCount = %d, want %d", got.EndpointCount, len(tt.parser.parsed.Endpoints))
			}
			if repo.schema == nil {
				t.Fatal("schema was not persisted")
			}
			if len(repo.endpoints) != 1 {
				t.Fatalf("persisted endpoints = %d, want 1", len(repo.endpoints))
			}
			// Verify test cases were generated
			if len(repo.endpoints[0].TestCases) != 1 {
				t.Fatalf("expected 1 generated test case on endpoint, got %d", len(repo.endpoints[0].TestCases))
			}
		})
	}
}

func TestSchemaServiceUploadSchema_Dedup(t *testing.T) {
	projectID := uuid.New()
	uploadedBy := uuid.New()
	existingID := uuid.New()

	repo := &fakeRepo{
		findResult: &models.Schema{
			GeneratorVersion: 2, // produced by the current generator
			ID:               existingID,
			SchemaHash:       "existing-hash",
			OpenAPIVersion:   "3.0.3",
		},
	}
	svc := NewSchemaService(fakeParser{
		parsed: parser.ParsedSchema{
			OpenAPIVersion: "3.0.3",
			SchemaHash:     "existing-hash",
			Endpoints:      []parser.Endpoint{{Method: "GET", Path: "/pets"}},
		},
	}, repo, ownedBy(uploadedBy), &fakeGenerator{}, DefaultLimits())

	got, err := svc.UploadSchema(context.Background(), UploadSchemaInput{
		ProjectID:  projectID,
		Version:    "1.0.0",
		UploadedBy: uploadedBy,
		RawBytes:   []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("UploadSchema() error = %v", err)
	}
	if got.SchemaID != existingID {
		t.Fatalf("SchemaID = %v, want %v (existing)", got.SchemaID, existingID)
	}
	if repo.schema != nil {
		t.Fatal("schema should not have been created (dedup)")
	}
}

func TestSchemaServiceUploadSchema_EndpointDedupCopy(t *testing.T) {
	projectID := uuid.New()
	uploadedBy := uuid.New()
	oldEndpointID := uuid.New()

	// Setup repo returning a previous schema with a matching endpoint hash
	repo := &fakeRepo{
		latestSchema: &models.Schema{
			GeneratorVersion: 2, // produced by the current generator
			ID:               uuid.New(),
			Endpoints: []models.Endpoint{
				{
					ID:           oldEndpointID,
					Method:       "GET",
					Path:         "/pets",
					EndpointHash: "identical-hash",
				},
			},
		},
		// Mock test cases on the old endpoint
		testCases: []models.TestCase{
			{
				Category:       models.CategoryPositive,
				PayloadJSON:    []byte(`{"body":"copied"}`),
				ExpectedStatus: 200,
			},
		},
	}

	// Parser returns endpoint with matching hash
	mockParser := fakeParser{
		parsed: parser.ParsedSchema{
			OpenAPIVersion: "3.0.3",
			SchemaHash:     "new-schema-hash",
			Endpoints: []parser.Endpoint{
				{
					Method:       "GET",
					Path:         "/pets",
					EndpointHash: "identical-hash",
				},
			},
		},
	}

	svc := NewSchemaService(mockParser, repo, ownedBy(uploadedBy), &fakeGenerator{}, DefaultLimits())

	_, err := svc.UploadSchema(context.Background(), UploadSchemaInput{
		ProjectID:  projectID,
		Version:    "1.1.0",
		UploadedBy: uploadedBy,
		RawBytes:   []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("UploadSchema() error = %v", err)
	}

	if len(repo.endpoints) != 1 {
		t.Fatalf("expected 1 endpoint persisted, got %d", len(repo.endpoints))
	}

	// Verify test cases were copied instead of generated
	eps := repo.endpoints[0]
	if len(eps.TestCases) != 1 {
		t.Fatalf("expected 1 test case on endpoint, got %d", len(eps.TestCases))
	}
	if string(eps.TestCases[0].PayloadJSON) != `{"body":"copied"}` {
		t.Errorf("expected copied payload, got %s", string(eps.TestCases[0].PayloadJSON))
	}
}

func TestSchemaServiceUploadSchema_AuthChangeDedupRegeneratesSecurity(t *testing.T) {
	projectID := uuid.New()
	uploadedBy := uuid.New()
	oldEndpointID := uuid.New()

	// Previous schema: GET /pets with AuthRequired=false
	repo := &fakeRepo{
		latestSchema: &models.Schema{
			GeneratorVersion: 2, // produced by the current generator
			ID:               uuid.New(),
			Endpoints: []models.Endpoint{
				{
					ID:                 oldEndpointID,
					Method:             "GET",
					Path:               "/pets",
					EndpointHash:       "old-hash",
					AuthRequired:       false,
					ParametersJSON:     []byte(`[]`),
					RequestSchemaJSON:  []byte(`{}`),
					ResponseSchemaJSON: []byte(`{}`),
				},
			},
		},
		// Old endpoint has positive + security test cases
		testCases: []models.TestCase{
			{
				Category:       models.CategoryPositive,
				PayloadJSON:    []byte(`{"body":"positive-copied"}`),
				ExpectedStatus: 200,
			},
			{
				Category:       models.CategorySecurity,
				PayloadJSON:    []byte(`{"body":"old-security"}`),
				ExpectedStatus: 401,
			},
		},
	}

	// New schema: same Method+Path, same params/request/response, but AuthRequired changed to true
	// EndpointHash will differ because the parser includes AuthRequired in the hash
	mockParser := fakeParser{
		parsed: parser.ParsedSchema{
			OpenAPIVersion: "3.0.3",
			SchemaHash:     "new-schema-hash",
			Endpoints: []parser.Endpoint{
				{
					Method:             "GET",
					Path:               "/pets",
					EndpointHash:       "new-hash-auth-changed",
					AuthRequired:       true,
					ParametersJSON:     json.RawMessage(`[]`),
					RequestSchemaJSON:  json.RawMessage(`{}`),
					ResponseSchemaJSON: json.RawMessage(`{}`),
				},
			},
		},
	}

	// Generator returns security cases that should replace old ones
	gen := &fakeGenerator{
		cases: []models.TestCase{
			{Category: models.CategoryPositive, PayloadJSON: []byte(`{"body":"gen-positive"}`), ExpectedStatus: 200},
			{Category: models.CategorySecurity, PayloadJSON: []byte(`{"body":"new-security"}`), ExpectedStatus: 401},
		},
	}

	svc := NewSchemaService(mockParser, repo, ownedBy(uploadedBy), gen, DefaultLimits())

	_, err := svc.UploadSchema(context.Background(), UploadSchemaInput{
		ProjectID:  projectID,
		Version:    "2.0.0",
		UploadedBy: uploadedBy,
		RawBytes:   []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("UploadSchema() error = %v", err)
	}

	if len(repo.endpoints) != 1 {
		t.Fatalf("expected 1 endpoint, got %d", len(repo.endpoints))
	}

	ep := repo.endpoints[0]
	// Should have: 1 copied positive + 1 new security = 2 total
	if len(ep.TestCases) != 2 {
		t.Fatalf("expected 2 test cases (1 copied positive + 1 new security), got %d", len(ep.TestCases))
	}

	// Verify the positive case was copied (not regenerated)
	var foundCopiedPositive, foundNewSecurity bool
	for _, tc := range ep.TestCases {
		if tc.Category == models.CategoryPositive && string(tc.PayloadJSON) == `{"body":"positive-copied"}` {
			foundCopiedPositive = true
		}
		if tc.Category == models.CategorySecurity && string(tc.PayloadJSON) == `{"body":"new-security"}` {
			foundNewSecurity = true
		}
	}
	if !foundCopiedPositive {
		t.Error("expected positive test case to be copied from old endpoint, but it was not found")
	}
	if !foundNewSecurity {
		t.Error("expected security test case to be freshly generated, but it was not found")
	}
}

func TestSchemaServiceListSchemas(t *testing.T) {
	projectID := uuid.New()
	userID := uuid.New()
	schemaID := uuid.New()

	repo := &fakeRepo{
		listResult: []models.Schema{
			{
				ID:             schemaID,
				ProjectID:      projectID,
				Version:        "1.0.0",
				OpenAPIVersion: "3.0.3",
				UploadedAt:     time.Now(),
			},
		},
		endpoints: []models.Endpoint{
			{ID: uuid.New()},
			{ID: uuid.New()},
		}, // reported as 2 endpoints by CountEndpointsBySchema
	}

	svc := NewSchemaService(fakeParser{}, repo, ownedBy(userID), &fakeGenerator{}, DefaultLimits())
	items, err := svc.ListSchemas(context.Background(), userID, projectID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}

	if items[0].SchemaID != schemaID {
		t.Errorf("expected schema ID %s, got %s", schemaID, items[0].SchemaID)
	}
	if items[0].EndpointCount != 2 {
		t.Errorf("expected 2 endpoints, got %d", items[0].EndpointCount)
	}
}

func TestSchemaServiceGetSchemaDetail(t *testing.T) {
	schemaID := uuid.New()
	userID := uuid.New()

	repo := &fakeRepo{
		findByIDDetailsResult: &models.Schema{
			ID:             schemaID,
			ProjectID:      uuid.New(),
			Version:        "1.0.0",
			OpenAPIVersion: "3.0.3",
			UploadedAt:     time.Now(),
			Endpoints: []models.Endpoint{
				{
					ID:           uuid.New(),
					Method:       "GET",
					Path:         "/pets",
					AuthRequired: true,
					TestCases: []models.TestCase{
						{Category: models.CategoryPositive},
						{Category: models.CategoryPositive},
						{Category: models.CategoryNegative},
					},
				},
			},
		},
	}

	svc := NewSchemaService(fakeParser{}, repo, ownedBy(userID), &fakeGenerator{}, DefaultLimits())
	detail, err := svc.GetSchemaDetail(context.Background(), userID, schemaID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if detail.SchemaID != schemaID {
		t.Errorf("expected schema ID %s, got %s", schemaID, detail.SchemaID)
	}
	if detail.TotalEndpoints != 1 {
		t.Errorf("expected 1 endpoint, got %d", detail.TotalEndpoints)
	}
	if detail.TotalTestCases != 3 {
		t.Errorf("expected 3 test cases, got %d", detail.TotalTestCases)
	}

	ep := detail.Endpoints[0]
	if ep.TestCounts["positive"] != 2 {
		t.Errorf("expected 2 positive tests, got %d", ep.TestCounts["positive"])
	}
	if ep.TestCounts["negative"] != 1 {
		t.Errorf("expected 1 negative test, got %d", ep.TestCounts["negative"])
	}
}

// --- Tenant isolation & limits ---

func TestSchemaServiceUpload_OlderGeneratorVersionIsRegenerated(t *testing.T) {
	user := uuid.New()
	repo := &fakeRepo{
		// Identical schema, but generated by generator v1.
		findResult: &models.Schema{ID: uuid.New(), SchemaHash: "hash", GeneratorVersion: 1},
		latestSchema: &models.Schema{GeneratorVersion: 1, Endpoints: []models.Endpoint{
			{ID: uuid.New(), Method: "GET", Path: "/pets", EndpointHash: "h"},
		}},
		testCases: []models.TestCase{{Category: models.CategoryPositive, Name: "old v1 case"}},
	}
	gen := &fakeGenerator{cases: []models.TestCase{{Category: models.CategoryPositive, RuleID: "POS-VALID", Name: "new"}}}
	svc := NewSchemaService(validParsed(), repo, ownedBy(user), gen, DefaultLimits())

	res, err := svc.UploadSchema(context.Background(), UploadSchemaInput{ProjectID: uuid.New(), Version: "1", UploadedBy: user, RawBytes: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if repo.schema == nil || res.SchemaID == repo.findResult.ID {
		t.Fatal("an identical upload whose tests came from an older generator must create a new, regenerated schema")
	}
	if repo.schema.GeneratorVersion != 2 {
		t.Fatalf("GeneratorVersion = %d, want 2", repo.schema.GeneratorVersion)
	}
	if got := repo.endpoints[0].TestCases; len(got) != 1 || got[0].RuleID != "POS-VALID" {
		t.Fatalf("test cases = %+v; v1 cases must not be copied", got)
	}
}

func TestSchemaServiceGetTestCases_ExposesRuleAndExpectation(t *testing.T) {
	user := uuid.New()
	repo := &fakeRepo{testCases: []models.TestCase{
		{ID: uuid.New(), RuleID: "NEG-MISSING-FIELD", Name: "Missing required body field `name`",
			ExpectationJSON: []byte(`{"status_classes":[4],"validate_body":true}`), ExpectedStatus: 400},
		{ID: uuid.New(), ExpectedStatus: 418}, // legacy case without expectation
	}}
	svc := NewSchemaService(fakeParser{}, repo, ownedBy(user), &fakeGenerator{}, DefaultLimits())
	got, err := svc.GetTestCasesByEndpoint(context.Background(), user, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Expected != "4xx" || !got[0].ValidatesBody || got[0].RuleID != "NEG-MISSING-FIELD" {
		t.Fatalf("v2 case = %+v", got[0])
	}
	if got[1].Expected != "418" {
		t.Fatalf("legacy case expected = %q, want exact legacy status", got[1].Expected)
	}
}

func validParsed() fakeParser {
	return fakeParser{parsed: parser.ParsedSchema{
		OpenAPIVersion: "3.0.3",
		SchemaHash:     "hash",
		Endpoints: []parser.Endpoint{{
			Method: "GET", Path: "/pets", EndpointHash: "h",
			ParametersJSON: json.RawMessage(`[]`), RequestSchemaJSON: json.RawMessage(`{}`), ResponseSchemaJSON: json.RawMessage(`{}`),
		}},
	}}
}

func TestSchemaServiceUpload_RejectsProjectOwnedByAnotherUser(t *testing.T) {
	attacker, victim := uuid.New(), uuid.New()
	repo := &fakeRepo{}
	svc := NewSchemaService(validParsed(), repo, ownedBy(victim), &fakeGenerator{}, DefaultLimits())

	_, err := svc.UploadSchema(context.Background(), UploadSchemaInput{
		ProjectID: uuid.New(), Version: "1", UploadedBy: attacker, RawBytes: []byte(`{}`),
	})
	if kindOf(err) != KindNotFound {
		t.Fatalf("err = %v, want not-found for a project owned by another user", err)
	}
	if repo.schema != nil {
		t.Fatal("schema must not be persisted into another user's project")
	}
}

func TestSchemaServiceUpload_ParseErrorIsInvalid(t *testing.T) {
	user := uuid.New()
	svc := NewSchemaService(fakeParser{err: errors.New("bad yaml")}, &fakeRepo{}, ownedBy(user), &fakeGenerator{}, DefaultLimits())
	_, err := svc.UploadSchema(context.Background(), UploadSchemaInput{
		ProjectID: uuid.New(), Version: "1", UploadedBy: user, RawBytes: []byte(`x`),
	})
	if kindOf(err) != KindInvalid {
		t.Fatalf("err = %v, want KindInvalid", err)
	}
}

func TestSchemaServiceUpload_SchemaQuota(t *testing.T) {
	user := uuid.New()
	projects := ownedBy(user)
	projects.schemaCount = int64(DefaultLimits().MaxSchemasPerProject)
	svc := NewSchemaService(validParsed(), &fakeRepo{}, projects, &fakeGenerator{}, DefaultLimits())
	_, err := svc.UploadSchema(context.Background(), UploadSchemaInput{
		ProjectID: uuid.New(), Version: "1", UploadedBy: user, RawBytes: []byte(`{}`),
	})
	if kindOf(err) != KindQuota {
		t.Fatalf("err = %v, want KindQuota", err)
	}
}

func TestSchemaServiceUpload_EndpointLimit(t *testing.T) {
	user := uuid.New()
	limits := DefaultLimits()
	limits.MaxEndpointsPerSchema = 0
	svc := NewSchemaService(validParsed(), &fakeRepo{}, ownedBy(user), &fakeGenerator{}, limits)
	_, err := svc.UploadSchema(context.Background(), UploadSchemaInput{
		ProjectID: uuid.New(), Version: "1", UploadedBy: user, RawBytes: []byte(`{}`),
	})
	if kindOf(err) != KindInvalid {
		t.Fatalf("err = %v, want KindInvalid", err)
	}
}

func TestSchemaServiceReads_HideOtherTenantsData(t *testing.T) {
	caller, owner := uuid.New(), uuid.New()
	repo := &fakeRepo{
		findByIDDetailsResult: &models.Schema{ID: uuid.New()},
		testCases:             []models.TestCase{{ID: uuid.New()}},
	}
	svc := NewSchemaService(fakeParser{}, repo, ownedBy(owner), &fakeGenerator{}, DefaultLimits())

	if _, err := svc.GetSchemaDetail(context.Background(), caller, uuid.New()); !errors.Is(err, ErrSchemaNotFound) {
		t.Fatalf("GetSchemaDetail err = %v, want ErrSchemaNotFound", err)
	}
	if _, err := svc.GetTestCasesByEndpoint(context.Background(), caller, uuid.New()); kindOf(err) != KindNotFound {
		t.Fatalf("GetTestCasesByEndpoint err = %v, want not found", err)
	}
	if _, err := svc.ListSchemas(context.Background(), caller, uuid.New()); kindOf(err) != KindNotFound {
		t.Fatalf("ListSchemas(project filter) err = %v, want not found", err)
	}
}
