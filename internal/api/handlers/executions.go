package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/service"
)

// ExecutionService is the interface the execution handler uses for all operations.
type ExecutionService interface {
	ExecuteSchemaTests(ctx context.Context, input service.ExecuteSchemaInput) (service.ExecutionRunResult, error)
	ListExecutions(ctx context.Context, userID, schemaID, runID uuid.UUID) (*service.ExecutionListResult, error)
	ListRuns(ctx context.Context, userID, schemaID uuid.UUID) ([]service.RunItem, error)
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

// Execute triggers test execution for all test cases under the given schema.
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

// ListRuns returns the most recent runs for the specified schema.
//
//	GET /api/schemas/:id/runs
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

	runs, err := h.service.ListRuns(c.Request.Context(), userID, schemaID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, runs)
}
