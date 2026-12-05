package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/regression"
)

// RegressionReporter is the interface the handler uses to fetch regression reports.
type RegressionReporter interface {
	GetRegressionReport(ctx context.Context, userID, schemaID uuid.UUID) (*regression.RegressionReport, error)
}

// RegressionHandler handles API requests for regression reports.
type RegressionHandler struct {
	service RegressionReporter
}

// NewRegressionHandler creates a new RegressionHandler.
func NewRegressionHandler(svc RegressionReporter) *RegressionHandler {
	return &RegressionHandler{service: svc}
}

// Get returns the regression report for the specified schema compared to
// its predecessor in the same project.
//
//	GET /api/schemas/:id/regression
func (h *RegressionHandler) Get(c *gin.Context) {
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

	result, err := h.service.GetRegressionReport(c.Request.Context(), userID, schemaID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}
