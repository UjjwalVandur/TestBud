package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/service"
)

// stubUploader is a minimal SchemaService that always succeeds.
type stubUploader struct{}

func (s stubUploader) UploadSchema(_ context.Context, _ service.UploadSchemaInput) (service.UploadSchemaResult, error) {
	return service.UploadSchemaResult{}, nil
}

func (s stubUploader) ListSchemas(_ context.Context, _ uuid.UUID, _ uuid.UUID) ([]service.SchemaListItem, error) {
	return nil, nil
}

func (s stubUploader) GetSchemaDetail(_ context.Context, _, _ uuid.UUID) (*service.SchemaDetailResult, error) {
	return nil, nil
}

func (s stubUploader) GetTestCasesByEndpoint(_ context.Context, _, _ uuid.UUID) ([]service.TestCaseDetail, error) {
	return nil, nil
}

// stubLookup is a minimal UserLookup that returns a fixed user ID for any key.
type stubLookup struct {
	userID uuid.UUID
}

func (s stubLookup) FindUserIDByAPIKey(_ context.Context, _ string) (uuid.UUID, error) {
	return s.userID, nil
}

func (s stubLookup) FindUserIDByClerkID(_ context.Context, _ string) (uuid.UUID, error) {
	return s.userID, nil
}

func (s stubLookup) CreateClerkUser(_ context.Context, _, _ string) (uuid.UUID, error) {
	return s.userID, nil
}

func TestRouterHealthEndpoint(t *testing.T) {
	r := NewRouter(RouterDependencies{
		Logger:        slog.Default(),
		SchemaService: stubUploader{},
		UserLookup:    stubLookup{userID: uuid.New()},
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRouterAPIRoutesRequireAuth(t *testing.T) {
	r := NewRouter(RouterDependencies{
		Logger:        slog.Default(),
		SchemaService: stubUploader{},
		UserLookup:    stubLookup{userID: uuid.Nil}, // always returns Nil → invalid key
	})

	// POST to /api/schemas without API key should get 401.
	req := httptest.NewRequest(http.MethodPost, "/api/schemas", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("POST /api/schemas without key: status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestRouterRequestLoggerNilLogger(t *testing.T) {
	// Verify the router doesn't panic with a nil logger.
	r := NewRouter(RouterDependencies{
		Logger:        nil,
		SchemaService: stubUploader{},
		UserLookup:    stubLookup{userID: uuid.New()},
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health with nil logger: status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRouterNewRoutesRequireAuth(t *testing.T) {
	r := NewRouter(RouterDependencies{
		Logger:        slog.Default(),
		SchemaService: stubUploader{},
		UserLookup:    stubLookup{userID: uuid.Nil},
	})
	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/projects"},
		{http.MethodPost, "/api/projects"},
		{http.MethodGet, "/api/keys"},
		{http.MethodPost, "/api/keys"},
		{http.MethodDelete, "/api/keys/" + uuid.NewString()},
		{http.MethodGet, "/api/schemas/" + uuid.NewString() + "/runs"},
		{http.MethodPost, "/api/projects/" + uuid.NewString() + "/targets"},
	}
	for _, rt := range routes {
		req := httptest.NewRequest(rt.method, rt.path, nil)
		req.Header.Set("X-API-Key", "revoked")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", rt.method, rt.path, rec.Code)
		}
	}
}
