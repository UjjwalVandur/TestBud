package handlers

import (
	"context"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/service"
)

const maxSchemaUploadBytes = 5 << 20

// SchemaService is the interface the schema handler uses for all operations.
type SchemaService interface {
	UploadSchema(ctx context.Context, input service.UploadSchemaInput) (service.UploadSchemaResult, error)
	ListSchemas(ctx context.Context, userID uuid.UUID, projectID uuid.UUID) ([]service.SchemaListItem, error)
	GetSchemaDetail(ctx context.Context, userID, schemaID uuid.UUID) (*service.SchemaDetailResult, error)
	GetTestCasesByEndpoint(ctx context.Context, userID, endpointID uuid.UUID) ([]service.TestCaseDetail, error)
}

type SchemaHandler struct {
	service SchemaService
}

func NewSchemaHandler(svc SchemaService) *SchemaHandler {
	return &SchemaHandler{service: svc}
}

func (h *SchemaHandler) Upload(c *gin.Context) {
	if h.service == nil {
		respondError(c, errNotConfigured)
		return
	}

	// Derive the uploader identity from the authenticated user in context,
	// not from user-supplied form data (DEV-5 security fix).
	uploadedBy, ok := requireUser(c)
	if !ok {
		return
	}

	// Cap the whole multipart body, not just the file part.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSchemaUploadBytes+(1<<20))

	projectID, err := uuid.Parse(c.PostForm("project_id"))
	if err != nil {
		respondBadRequest(c, "project_id must be a valid UUID")
		return
	}
	version := c.PostForm("version")
	if version == "" {
		respondBadRequest(c, "version is required")
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		respondBadRequest(c, "file is required (max 5MB)")
		return
	}
	if file.Size > maxSchemaUploadBytes {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, errorBody{Error: "schema file exceeds 5MB limit", Code: "file_too_large"})
		return
	}

	opened, err := file.Open()
	if err != nil {
		respondBadRequest(c, "could not open uploaded file")
		return
	}
	defer opened.Close()

	raw, err := io.ReadAll(io.LimitReader(opened, maxSchemaUploadBytes+1))
	if err != nil {
		respondBadRequest(c, "could not read uploaded file")
		return
	}
	if len(raw) > maxSchemaUploadBytes {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, errorBody{Error: "schema file exceeds 5MB limit", Code: "file_too_large"})
		return
	}

	result, err := h.service.UploadSchema(c.Request.Context(), service.UploadSchemaInput{
		ProjectID:  projectID,
		Version:    version,
		UploadedBy: uploadedBy,
		RawBytes:   raw,
	})
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, result)
}

// List returns all schemas for the authenticated user.
// Accepts an optional ?project_id= query parameter to filter by project.
//
//	GET /api/schemas
func (h *SchemaHandler) List(c *gin.Context) {
	if h.service == nil {
		respondError(c, errNotConfigured)
		return
	}

	userID, ok := requireUser(c)
	if !ok {
		return
	}

	var projectID uuid.UUID
	if pidStr := c.Query("project_id"); pidStr != "" {
		parsed, err := uuid.Parse(pidStr)
		if err != nil {
			respondBadRequest(c, "project_id must be a valid UUID")
			return
		}
		projectID = parsed
	}

	items, err := h.service.ListSchemas(c.Request.Context(), userID, projectID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, items)
}

// GetByID returns full schema details including endpoints and test case breakdowns.
//
//	GET /api/schemas/:id
func (h *SchemaHandler) GetByID(c *gin.Context) {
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

	result, err := h.service.GetSchemaDetail(c.Request.Context(), userID, schemaID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}

// GetTestCases returns the generated test cases for a specific endpoint.
//
//	GET /api/endpoints/:endpoint_id/testcases
func (h *SchemaHandler) GetTestCases(c *gin.Context) {
	if h.service == nil {
		respondError(c, errNotConfigured)
		return
	}

	userID, ok := requireUser(c)
	if !ok {
		return
	}
	endpointID, ok := uuidParam(c, "endpoint_id")
	if !ok {
		return
	}

	result, err := h.service.GetTestCasesByEndpoint(c.Request.Context(), userID, endpointID)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}
