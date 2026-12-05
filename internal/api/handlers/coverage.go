package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/service"
)

// CoverageReporter is the interface the handler uses to fetch coverage reports.
type CoverageReporter interface {
	GetCoverageReport(ctx context.Context, userID, schemaID uuid.UUID) (*service.CoverageReportResult, error)
}

// CoverageHandler handles API requests for coverage reports.
type CoverageHandler struct {
	service CoverageReporter
}

// NewCoverageHandler creates a new CoverageHandler.
func NewCoverageHandler(svc CoverageReporter) *CoverageHandler {
	return &CoverageHandler{service: svc}
}

// Get returns the coverage report for the specified schema.
//
//	GET /api/schemas/:id/coverage
func (h *CoverageHandler) Get(c *gin.Context) {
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

	result, err := h.service.GetCoverageReport(c.Request.Context(), userID, schemaID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}
