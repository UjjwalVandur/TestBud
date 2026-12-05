package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/repository"
)

func TestProjectService_Create(t *testing.T) {
	user := uuid.New()
	repo := &fakeProjects{}
	svc := NewProjectService(repo, DefaultLimits())

	p, err := svc.CreateProject(context.Background(), user, "  Payments API  ")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Payments API" || len(repo.created) != 1 || repo.created[0].OwnerID != user {
		t.Fatalf("project = %+v, created = %+v", p, repo.created)
	}

	for _, name := range []string{"", "   ", strings.Repeat("x", 101)} {
		if _, err := svc.CreateProject(context.Background(), user, name); kindOf(err) != KindInvalid {
			t.Errorf("name %q: err = %v, want invalid", name, err)
		}
	}
}

func TestProjectService_CreateLimitsAndDuplicates(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxProjectsPerUser = 1
	full := &fakeProjects{projects: []models.Project{{ID: uuid.New()}}}
	if _, err := NewProjectService(full, limits).CreateProject(context.Background(), uuid.New(), "x"); kindOf(err) != KindQuota {
		t.Fatalf("err = %v, want quota", err)
	}

	dup := &fakeProjects{createErr: repository.ErrDuplicate}
	if _, err := NewProjectService(dup, DefaultLimits()).CreateProject(context.Background(), uuid.New(), "x"); kindOf(err) != KindConflict {
		t.Fatalf("err = %v, want conflict", err)
	}
}

func TestProjectService_GetIsOwnerScoped(t *testing.T) {
	owner := uuid.New()
	pid := uuid.New()
	repo := &fakeProjects{owner: owner, projects: []models.Project{{ID: pid, OwnerID: owner, Name: "A"}}}
	svc := NewProjectService(repo, DefaultLimits())

	if p, err := svc.GetProject(context.Background(), owner, pid); err != nil || p.ID != pid {
		t.Fatalf("owner get: %+v, %v", p, err)
	}
	if _, err := svc.GetProject(context.Background(), uuid.New(), pid); kindOf(err) != KindNotFound {
		t.Fatalf("other user get: err = %v, want not found", err)
	}
}

// --- API keys ---

type fakeKeys struct {
	keys    []models.APIKey
	active  int64
	revoked bool
}

func (f *fakeKeys) CreateAPIKey(_ context.Context, k *models.APIKey) error {
	k.ID = uuid.New()
	k.CreatedAt = time.Now()
	f.keys = append(f.keys, *k)
	return nil
}
func (f *fakeKeys) ListAPIKeys(context.Context, uuid.UUID) ([]models.APIKey, error) {
	return f.keys, nil
}
func (f *fakeKeys) CountActiveAPIKeys(context.Context, uuid.UUID) (int64, error) {
	return f.active, nil
}
func (f *fakeKeys) RevokeAPIKey(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return f.revoked, nil
}

func TestAPIKeyService_CreateStoresOnlyHash(t *testing.T) {
	repo := &fakeKeys{}
	created, err := NewAPIKeyService(repo, DefaultLimits()).CreateAPIKey(context.Background(), uuid.New(), "CI")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Key, "tb_") || created.Prefix != created.Key[:8] {
		t.Fatalf("created = %+v", created)
	}
	stored := repo.keys[0]
	if stored.KeyHash == created.Key || strings.Contains(stored.KeyHash, created.Key) || len(stored.KeyHash) != 64 {
		t.Fatalf("stored key must be a hash, got %q", stored.KeyHash)
	}
}

func TestAPIKeyService_LimitAndRevoke(t *testing.T) {
	svc := NewAPIKeyService(&fakeKeys{active: int64(DefaultLimits().MaxAPIKeysPerUser)}, DefaultLimits())
	if _, err := svc.CreateAPIKey(context.Background(), uuid.New(), "x"); kindOf(err) != KindQuota {
		t.Fatalf("err = %v, want quota", err)
	}
	if err := NewAPIKeyService(&fakeKeys{revoked: false}, DefaultLimits()).RevokeAPIKey(context.Background(), uuid.New(), uuid.New()); kindOf(err) != KindNotFound {
		t.Fatalf("revoke unknown key: err = %v, want not found", err)
	}
}

// --- Targets ---

type fakeTargetRepo struct {
	byHost   map[string]*models.TargetDomain
	verified []uuid.UUID
}

func newFakeTargetRepo() *fakeTargetRepo {
	return &fakeTargetRepo{byHost: map[string]*models.TargetDomain{}}
}
func (f *fakeTargetRepo) CreateTarget(_ context.Context, t *models.TargetDomain) error {
	t.ID = uuid.New()
	f.byHost[t.Host] = t
	return nil
}
func (f *fakeTargetRepo) ListTargets(context.Context, uuid.UUID) ([]models.TargetDomain, error) {
	var out []models.TargetDomain
	for _, t := range f.byHost {
		out = append(out, *t)
	}
	return out, nil
}
func (f *fakeTargetRepo) FindTarget(_ context.Context, _ uuid.UUID, host string) (*models.TargetDomain, error) {
	return f.byHost[host], nil
}
func (f *fakeTargetRepo) FindTargetByID(_ context.Context, _ uuid.UUID, id uuid.UUID) (*models.TargetDomain, error) {
	for _, t := range f.byHost {
		if t.ID == id {
			return t, nil
		}
	}
	return nil, nil
}
func (f *fakeTargetRepo) MarkTargetVerified(_ context.Context, id uuid.UUID, at time.Time) error {
	f.verified = append(f.verified, id)
	for _, t := range f.byHost {
		if t.ID == id {
			t.VerifiedAt = &at
		}
	}
	return nil
}
func (f *fakeTargetRepo) CountTargets(context.Context, uuid.UUID) (int64, error) {
	return int64(len(f.byHost)), nil
}

type fakeVerifier struct{ err error }

func (f fakeVerifier) Verify(context.Context, string, string) error { return f.err }

func TestNormalizeHost(t *testing.T) {
	good := map[string]string{
		"api.example.com":                   "api.example.com",
		"https://API.Example.com:8443/v1?x": "api.example.com",
		"http://staging.my-app.io":          "staging.my-app.io",
	}
	for in, want := range good {
		if got, err := NormalizeHost(in); err != nil || got != want {
			t.Errorf("NormalizeHost(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "localhost", "10.0.0.1", "https://[::1]", "bad_host.com", "-a.com"} {
		if _, err := NormalizeHost(in); err == nil {
			t.Errorf("NormalizeHost(%q) should fail", in)
		}
	}
}

func TestTargetService_AddVerifyFlow(t *testing.T) {
	user, project := uuid.New(), uuid.New()
	repo := newFakeTargetRepo()
	svc := NewTargetService(repo, ownedBy(user), fakeVerifier{}, DefaultLimits())

	item, err := svc.AddTarget(context.Background(), user, project, "https://api.example.com/v1")
	if err != nil {
		t.Fatal(err)
	}
	if item.Host != "api.example.com" || item.Verified || item.DNSRecordName != "_testbud-verify.api.example.com" ||
		!strings.HasPrefix(item.DNSRecordValue, "testbud-verify=") || item.HTTPBody == "" {
		t.Fatalf("item = %+v", item)
	}

	again, err := svc.AddTarget(context.Background(), user, project, "api.example.com")
	if err != nil || again.ID != item.ID {
		t.Fatalf("adding the same host must be idempotent: %+v, %v", again, err)
	}

	if ok, _ := svc.IsHostVerified(context.Background(), project, "api.example.com"); ok {
		t.Fatal("host must not be verified before verification")
	}
	verified, err := svc.VerifyTarget(context.Background(), user, project, item.ID)
	if err != nil || !verified.Verified || verified.VerifiedAt == nil {
		t.Fatalf("verify: %+v, %v", verified, err)
	}
	if ok, _ := svc.IsHostVerified(context.Background(), project, "API.example.com."); !ok {
		t.Fatal("host must be verified after verification (case/trailing-dot insensitive)")
	}
}

func TestTargetService_VerificationFailureAndIsolation(t *testing.T) {
	user, project := uuid.New(), uuid.New()
	repo := newFakeTargetRepo()
	svc := NewTargetService(repo, ownedBy(user), fakeVerifier{err: errors.New("no TXT record")}, DefaultLimits())
	item, _ := svc.AddTarget(context.Background(), user, project, "api.example.com")

	_, err := svc.VerifyTarget(context.Background(), user, project, item.ID)
	if e := AsError(err); e == nil || e.Code != "verification_failed" {
		t.Fatalf("err = %v, want verification_failed", err)
	}
	if len(repo.verified) != 0 {
		t.Fatal("failed verification must not mark the target verified")
	}

	if _, err := svc.AddTarget(context.Background(), uuid.New(), project, "x.example.com"); kindOf(err) != KindNotFound {
		t.Fatalf("other user add: err = %v, want not found", err)
	}
}

func TestProjectService_SetVariables(t *testing.T) {
	owner, pid := uuid.New(), uuid.New()
	repo := &fakeProjects{owner: owner, projects: []models.Project{{ID: pid, OwnerID: owner, Name: "A"}}}
	svc := NewProjectService(repo, DefaultLimits())

	if _, err := svc.SetVariables(context.Background(), owner, pid, map[string]string{"petId": "42", "org.id": "x"}); err != nil {
		t.Fatal(err)
	}
	if repo.variables["petId"] != "42" {
		t.Fatalf("variables = %v", repo.variables)
	}
	for _, bad := range []map[string]string{
		{"1abc": "x"}, {"has space": "x"}, {"ok": strings.Repeat("v", 1025)},
	} {
		if _, err := svc.SetVariables(context.Background(), owner, pid, bad); kindOf(err) != KindInvalid {
			t.Errorf("vars %v: err = %v, want invalid", bad, err)
		}
	}
	if _, err := svc.SetVariables(context.Background(), uuid.New(), pid, nil); kindOf(err) != KindNotFound {
		t.Fatalf("other user: err = %v, want not found", err)
	}
}
