package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/repository"
)

const maxProjectNameLen = 100

// ProjectItem is the API representation of a project.
type ProjectItem struct {
	ID        uuid.UUID         `json:"id"`
	Name      string            `json:"name"`
	CreatedAt string            `json:"created_at"`
	Variables map[string]string `json:"variables"`
}

const (
	maxProjectVariables  = 50
	maxVariableValueLen  = 1024
	variableNamePatternS = `^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`
)

var variableNamePattern = regexp.MustCompile(variableNamePatternS)

// ValidateVariables checks variable names and values (shared by project
// variables and per-run overrides).
func ValidateVariables(vars map[string]string) error {
	if len(vars) > maxProjectVariables {
		return Invalid("at most %d variables are allowed", maxProjectVariables)
	}
	for name, value := range vars {
		if !variableNamePattern.MatchString(name) {
			return Invalid("variable name %q must match %s", name, variableNamePatternS)
		}
		if len(value) > maxVariableValueLen {
			return Invalid("variable %q is longer than %d characters", name, maxVariableValueLen)
		}
	}
	return nil
}

// SetVariables replaces the project's variables.
func (s *ProjectService) SetVariables(ctx context.Context, userID, projectID uuid.UUID, vars map[string]string) (ProjectItem, error) {
	if err := s.access.Project(ctx, userID, projectID); err != nil {
		return ProjectItem{}, err
	}
	if vars == nil {
		vars = map[string]string{}
	}
	if err := ValidateVariables(vars); err != nil {
		return ProjectItem{}, err
	}
	if err := s.repo.UpdateProjectVariables(ctx, projectID, vars); err != nil {
		return ProjectItem{}, err
	}
	return s.GetProject(ctx, userID, projectID)
}

// ProjectService manages projects owned by the authenticated user.
type ProjectService struct {
	repo   repository.ProjectRepository
	access Access
	limits Limits
}

func NewProjectService(repo repository.ProjectRepository, limits Limits) *ProjectService {
	return &ProjectService{repo: repo, access: NewAccess(repo), limits: limits}
}

func (s *ProjectService) CreateProject(ctx context.Context, userID uuid.UUID, name string) (ProjectItem, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return ProjectItem{}, Invalid("project name is required")
	}
	if utf8.RuneCountInString(name) > maxProjectNameLen {
		return ProjectItem{}, Invalid("project name must be at most %d characters", maxProjectNameLen)
	}

	count, err := s.repo.CountProjectsByOwner(ctx, userID)
	if err != nil {
		return ProjectItem{}, err
	}
	if int(count) >= s.limits.MaxProjectsPerUser {
		return ProjectItem{}, QuotaExceeded("project_limit", fmt.Sprintf("project limit reached (%d)", s.limits.MaxProjectsPerUser))
	}

	project := &models.Project{OwnerID: userID, Name: name}
	if err := s.repo.CreateProject(ctx, project); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return ProjectItem{}, Conflict("project_exists", "a project with this name already exists")
		}
		return ProjectItem{}, err
	}
	return toProjectItem(*project), nil
}

func (s *ProjectService) ListProjects(ctx context.Context, userID uuid.UUID) ([]ProjectItem, error) {
	projects, err := s.repo.ListProjectsByOwner(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]ProjectItem, 0, len(projects))
	for _, p := range projects {
		items = append(items, toProjectItem(p))
	}
	return items, nil
}

func (s *ProjectService) GetProject(ctx context.Context, userID, projectID uuid.UUID) (ProjectItem, error) {
	if err := s.access.Project(ctx, userID, projectID); err != nil {
		return ProjectItem{}, err
	}
	project, err := s.repo.FindProjectByID(ctx, projectID)
	if err != nil {
		return ProjectItem{}, err
	}
	if project == nil {
		return ProjectItem{}, NotFound("project")
	}
	return toProjectItem(*project), nil
}

func toProjectItem(p models.Project) ProjectItem {
	return ProjectItem{ID: p.ID, Name: p.Name, CreatedAt: formatTime(p.CreatedAt), Variables: repository.DecodeVariables(p.Variables)}
}
