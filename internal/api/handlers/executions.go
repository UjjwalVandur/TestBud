package handlers

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/service"
)

// ExecutionService is the interface the execution handler uses for all operations.
type ExecutionService interface {
	ExecuteSchemaTests(ctx context.Context, input service.ExecuteSchemaInput) (service.ExecutionRunResult, error)
	ListExecutions(ctx context.Context, userID, schemaID, runID uuid.UUID) (*service.ExecutionListResult, error)
	StartRun(ctx context.Context, input service.ExecuteSchemaInput) (service.RunItem, error)
	GetRun(ctx context.Context, userID, runID uuid.UUID) (service.RunItem, error)
	CancelRun(ctx context.Context, userID, runID uuid.UUID) (service.RunItem, error)
	ListRuns(ctx context.Context, userID, schemaID uuid.UUID, before *time.Time, limit int) ([]service.RunItem, error)
}

// ExecutionHandler handles API requests for test execution.
type ExecutionHandler struct {
	service ExecutionService
}

// NewExecutionHandler creates a new ExecutionHandler.
func NewExecutionHandler(svc ExecutionService) *ExecutionHandler {
	return &ExecutionHandler{service: svc}
}

const maxExecuteBodyBytes = 64 << 10

// executeRequest is the JSON body expected by the Execute endpoint.
type executeRequest struct {
	TargetURL      string            `json:"target_url" binding:"required"`
	AuthHeaders    map[string]string `json:"auth_headers"`
	AltAuthHeaders map[string]string `json:"alt_auth_headers"`
	// Variables override project variables for this run.
	Variables map[string]string `json:"variables"`
}

// Execute runs all test cases and waits for the result (legacy synchronous
// API; prefer StartRun + GetRun). Large suites can exceed proxy timeouts.
//
//	POST /api/schemas/:id/executions
func (h *ExecutionHandler) Execute(c *gin.Context) {
	if h.service == nil {
		respondError(c, errNotConfigured)
		return
	}
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	schemaID, ok := uuidParam(c, "id")
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxExecuteBodyBytes)
	var req executeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondBadRequest(c, "request body must be JSON with a target_url")
		return
	}

	result, err := h.service.ExecuteSchemaTests(c.Request.Context(), service.ExecuteSchemaInput{
		UserID:         userID,
		SchemaID:       schemaID,
		TargetURL:      req.TargetURL,
		AuthHeaders:    req.AuthHeaders,
		AltAuthHeaders: req.AltAuthHeaders,
		Variables:      req.Variables,
	})
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}

// List returns the execution history for the specified schema.
//
//	GET /api/schemas/:id/executions
func (h *ExecutionHandler) List(c *gin.Context) {
	if h.service == nil {
		respondError(c, errNotConfigured)
		return
	}
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	schemaID, ok := uuidParam(c, "id")
	if !ok {
		return
	}

	var runID uuid.UUID
	if raw := c.Query("run_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			respondBadRequest(c, "run_id must be a valid UUID")
			return
		}
		runID = parsed
	}

	result, err := h.service.ListExecutions(c.Request.Context(), userID, schemaID, runID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}

// StartRun queues a run and returns immediately (202). Poll GetRun for progress.
//
//	POST /api/schemas/:id/runs
func (h *ExecutionHandler) StartRun(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	schemaID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxExecuteBodyBytes)
	var req executeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondBadRequest(c, "request body must be JSON with a target_url")
		return
	}
	run, err := h.service.StartRun(c.Request.Context(), service.ExecuteSchemaInput{
		UserID:         userID,
		SchemaID:       schemaID,
		TargetURL:      req.TargetURL,
		AuthHeaders:    req.AuthHeaders,
		AltAuthHeaders: req.AltAuthHeaders,
		Variables:      req.Variables,
	})
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Location", "/api/runs/"+run.RunID.String())
	c.JSON(http.StatusAccepted, run)
}

// GetRun returns a run's status and progress.
//
//	GET /api/runs/:run_id
func (h *ExecutionHandler) GetRun(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	runID, ok := uuidParam(c, "run_id")
	if !ok {
		return
	}
	run, err := h.service.GetRun(c.Request.Context(), userID, runID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

// CancelRun cancels a queued or running run.
//
//	POST /api/runs/:run_id/cancel
func (h *ExecutionHandler) CancelRun(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	runID, ok := uuidParam(c, "run_id")
	if !ok {
		return
	}
	run, err := h.service.CancelRun(c.Request.Context(), userID, runID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, run)
}

// ListRuns returns a page of runs for the schema, newest first.
//
//	GET /api/schemas/:id/runs?limit=50&before=<queued_at of the last item>
func (h *ExecutionHandler) ListRuns(c *gin.Context) {
	if h.service == nil {
		respondError(c, errNotConfigured)
		return
	}
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	schemaID, ok := uuidParam(c, "id")
	if !ok {
		return
	}

	limit := 0
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			respondBadRequest(c, "limit must be a positive integer")
			return
		}
		limit = n
	}
	var before *time.Time
	if raw := c.Query("before"); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			respondBadRequest(c, "before must be an RFC 3339 timestamp")
			return
		}
		before = &t
	}

	runs, err := h.service.ListRuns(c.Request.Context(), userID, schemaID, before, limit)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}
