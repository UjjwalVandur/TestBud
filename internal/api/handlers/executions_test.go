package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/service"
)

// --- Fake ExecutionService ---

type fakeExecutionService struct {
	result *service.ExecutionListResult
	err    error
}

func (f *fakeExecutionService) ExecuteSchemaTests(_ context.Context, _ service.ExecuteSchemaInput) (service.ExecutionRunResult, error) {
	return service.ExecutionRunResult{}, nil
}

func (f *fakeExecutionService) ListExecutions(_ context.Context, _, _, _ uuid.UUID) (*service.ExecutionListResult, error) {
	return f.result, f.err
}

func (f *fakeExecutionService) ListRuns(_ context.Context, _, _ uuid.UUID, _ *time.Time, _ int) ([]service.RunItem, error) {
	return nil, f.err
}

func (f *fakeExecutionService) StartRun(_ context.Context, in service.ExecuteSchemaInput) (service.RunItem, error) {
	return service.RunItem{RunID: uuid.New(), SchemaID: in.SchemaID, Status: "queued"}, f.err
}

func (f *fakeExecutionService) GetRun(_ context.Context, _, runID uuid.UUID) (service.RunItem, error) {
	return service.RunItem{RunID: runID, Status: "running"}, f.err
}

func (f *fakeExecutionService) CancelRun(_ context.Context, _, runID uuid.UUID) (service.RunItem, error) {
	return service.RunItem{RunID: runID, Status: "cancelled"}, f.err
}

func TestExecutionHandlerList(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schemaID := uuid.New()

	tests := []struct {
		name       string
		id         string
		lister     *fakeExecutionService
		wantStatus int
	}{
		{
			name: "success",
			id:   schemaID.String(),
			lister: &fakeExecutionService{
				result: &service.ExecutionListResult{
					SchemaID: schemaID,
					Summary:  service.ExecutionSummary{Total: 5, Passed: 4, Failed: 1},
				},
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid uuid",
			id:         "bad-id",
			lister:     &fakeExecutionService{},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "service error",
			id:         schemaID.String(),
			lister:     &fakeExecutionService{err: errors.New("db error")},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := gin.New()
			handler := NewExecutionHandler(tt.lister)
			router.GET("/api/schemas/:id/executions", handler.List)

			req := authed(httptest.NewRequest(http.MethodGet, "/api/schemas/"+tt.id+"/executions", nil))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestExecutionHandler_RunEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewExecutionHandler(&fakeExecutionService{})
	router := gin.New()
	router.POST("/api/schemas/:id/runs", h.StartRun)
	router.GET("/api/runs/:run_id", h.GetRun)
	router.POST("/api/runs/:run_id/cancel", h.CancelRun)
	router.GET("/api/schemas/:id/runs", h.ListRuns)

	cases := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/api/schemas/" + uuid.NewString() + "/runs", `{"target_url":"https://api.example.com"}`, http.StatusAccepted},
		{http.MethodPost, "/api/schemas/" + uuid.NewString() + "/runs", `not json`, http.StatusBadRequest},
		{http.MethodGet, "/api/runs/" + uuid.NewString(), "", http.StatusOK},
		{http.MethodGet, "/api/runs/not-a-uuid", "", http.StatusBadRequest},
		{http.MethodPost, "/api/runs/" + uuid.NewString() + "/cancel", "", http.StatusOK},
		{http.MethodGet, "/api/schemas/" + uuid.NewString() + "/runs?limit=10&before=2026-12-06T10:00:00.123Z", "", http.StatusOK},
		{http.MethodGet, "/api/schemas/" + uuid.NewString() + "/runs?limit=0", "", http.StatusBadRequest},
		{http.MethodGet, "/api/schemas/" + uuid.NewString() + "/runs?before=yesterday", "", http.StatusBadRequest},
	}
	for _, tc := range cases {
		req := authed(httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s: status = %d, want %d (%s)", tc.method, tc.path, rec.Code, tc.want, rec.Body.String())
		}
		if tc.want == http.StatusAccepted && !strings.HasPrefix(rec.Header().Get("Location"), "/api/runs/") {
			t.Errorf("202 must include a Location header for polling, got %q", rec.Header().Get("Location"))
		}
	}
}
