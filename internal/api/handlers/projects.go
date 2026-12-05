package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/service"
)

const maxSmallJSONBody = 16 << 10

// ProjectService is the interface the project handler uses.
type ProjectService interface {
	CreateProject(ctx context.Context, userID uuid.UUID, name string) (service.ProjectItem, error)
	ListProjects(ctx context.Context, userID uuid.UUID) ([]service.ProjectItem, error)
	GetProject(ctx context.Context, userID, projectID uuid.UUID) (service.ProjectItem, error)
	SetVariables(ctx context.Context, userID, projectID uuid.UUID, vars map[string]string) (service.ProjectItem, error)
}

// TargetService is the interface the target-domain handler uses.
type TargetService interface {
	AddTarget(ctx context.Context, userID, projectID uuid.UUID, hostOrURL string) (service.TargetItem, error)
	ListTargets(ctx context.Context, userID, projectID uuid.UUID) ([]service.TargetItem, error)
	VerifyTarget(ctx context.Context, userID, projectID, targetID uuid.UUID) (service.TargetItem, error)
}

// ProjectHandler serves project and project-target endpoints.
type ProjectHandler struct {
	projects ProjectService
	targets  TargetService
}

func NewProjectHandler(projects ProjectService, targets TargetService) *ProjectHandler {
	return &ProjectHandler{projects: projects, targets: targets}
}

type createProjectRequest struct {
	Name string `json:"name"`
}

// Create creates a project owned by the caller.
//
//	POST /api/projects {"name": "..."}
func (h *ProjectHandler) Create(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	var req createProjectRequest
	if !bindJSON(c, &req) {
		return
	}
	project, err := h.projects.CreateProject(c.Request.Context(), userID, req.Name)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, project)
}

// List returns the caller's projects.
//
//	GET /api/projects
func (h *ProjectHandler) List(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	projects, err := h.projects.ListProjects(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, projects)
}

// Get returns one of the caller's projects.
//
//	GET /api/projects/:id
func (h *ProjectHandler) Get(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	projectID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	project, err := h.projects.GetProject(c.Request.Context(), userID, projectID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, project)
}

type setVariablesRequest struct {
	Variables map[string]string `json:"variables"`
}

// SetVariables replaces the project's variables, which fill generated
// path/query/header parameters with real values (e.g. an existing petId).
//
//	PUT /api/projects/:id/variables {"variables": {"petId": "42"}}
func (h *ProjectHandler) SetVariables(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	projectID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	var req setVariablesRequest
	if !bindJSON(c, &req) {
		return
	}
	project, err := h.projects.SetVariables(c.Request.Context(), userID, projectID, req.Variables)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, project)
}

type addTargetRequest struct {
	Host string `json:"host"`
}

// AddTarget registers a host for ownership verification (idempotent).
//
//	POST /api/projects/:id/targets {"host": "api.example.com"}
func (h *ProjectHandler) AddTarget(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	projectID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	var req addTargetRequest
	if !bindJSON(c, &req) {
		return
	}
	target, err := h.targets.AddTarget(c.Request.Context(), userID, projectID, req.Host)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, target)
}

// ListTargets lists the project's target hosts and their verification state.
//
//	GET /api/projects/:id/targets
func (h *ProjectHandler) ListTargets(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	projectID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	targets, err := h.targets.ListTargets(c.Request.Context(), userID, projectID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, targets)
}

// VerifyTarget checks the DNS/HTTP proof for a target.
//
//	POST /api/projects/:id/targets/:target_id/verify
func (h *ProjectHandler) VerifyTarget(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	projectID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	targetID, ok := uuidParam(c, "target_id")
	if !ok {
		return
	}
	target, err := h.targets.VerifyTarget(c.Request.Context(), userID, projectID, targetID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, target)
}

// bindJSON decodes a small JSON body or writes a 400 and returns false.
func bindJSON(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSmallJSONBody)
	if err := c.ShouldBindJSON(dst); err != nil {
		respondBadRequest(c, "request body must be valid JSON")
		return false
	}
	return true
}
