package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/UjjwalVandur/TestBud/internal/models"
)

// ErrDuplicate is returned when a unique constraint is violated.
var ErrDuplicate = errors.New("duplicate record")

// ProjectRepository persists projects and answers ownership questions for
// every project-scoped resource.
type ProjectRepository interface {
	CreateProject(ctx context.Context, project *models.Project) error
	ListProjectsByOwner(ctx context.Context, ownerID uuid.UUID) ([]models.Project, error)
	FindProjectByID(ctx context.Context, id uuid.UUID) (*models.Project, error)
	CountProjectsByOwner(ctx context.Context, ownerID uuid.UUID) (int64, error)
	CountSchemasInProject(ctx context.Context, projectID uuid.UUID) (int64, error)
	UpdateProjectVariables(ctx context.Context, projectID uuid.UUID, variables map[string]string) error
	// ProjectVariables returns the project's variables (empty map if none).
	ProjectVariables(ctx context.Context, projectID uuid.UUID) (map[string]string, error)

	ProjectOwner(ctx context.Context, projectID uuid.UUID) (uuid.UUID, error)
	SchemaOwner(ctx context.Context, schemaID uuid.UUID) (uuid.UUID, error)
	EndpointOwner(ctx context.Context, endpointID uuid.UUID) (uuid.UUID, error)
	RunOwner(ctx context.Context, runID uuid.UUID) (uuid.UUID, error)
}

type GormProjectRepository struct {
	db *gorm.DB
}

func NewGormProjectRepository(db *gorm.DB) *GormProjectRepository {
	return &GormProjectRepository{db: db}
}

func (r *GormProjectRepository) CreateProject(ctx context.Context, project *models.Project) error {
	if err := r.db.WithContext(ctx).Create(project).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrDuplicate
		}
		return fmt.Errorf("create project: %w", err)
	}
	return nil
}

func (r *GormProjectRepository) ListProjectsByOwner(ctx context.Context, ownerID uuid.UUID) ([]models.Project, error) {
	var projects []models.Project
	if err := r.db.WithContext(ctx).
		Where("owner_id = ?", ownerID).
		Order("created_at ASC").
		Find(&projects).Error; err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}

// FindProjectByID returns nil, nil when the project does not exist.
func (r *GormProjectRepository) FindProjectByID(ctx context.Context, id uuid.UUID) (*models.Project, error) {
	var project models.Project
	err := r.db.WithContext(ctx).First(&project, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find project: %w", err)
	}
	return &project, nil
}

func (r *GormProjectRepository) CountProjectsByOwner(ctx context.Context, ownerID uuid.UUID) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.Project{}).Where("owner_id = ?", ownerID).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count projects: %w", err)
	}
	return n, nil
}

func (r *GormProjectRepository) CountSchemasInProject(ctx context.Context, projectID uuid.UUID) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.Schema{}).Where("project_id = ?", projectID).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count schemas: %w", err)
	}
	return n, nil
}

func (r *GormProjectRepository) UpdateProjectVariables(ctx context.Context, projectID uuid.UUID, variables map[string]string) error {
	raw, err := json.Marshal(variables)
	if err != nil {
		return fmt.Errorf("marshal variables: %w", err)
	}
	if err := r.db.WithContext(ctx).Model(&models.Project{}).
		Where("id = ?", projectID).
		Update("variables", datatypes.JSON(raw)).Error; err != nil {
		return fmt.Errorf("update project variables: %w", err)
	}
	return nil
}

func (r *GormProjectRepository) ProjectVariables(ctx context.Context, projectID uuid.UUID) (map[string]string, error) {
	var project models.Project
	err := r.db.WithContext(ctx).Select("variables").First(&project, "id = ?", projectID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load project variables: %w", err)
	}
	return DecodeVariables(project.Variables), nil
}

// DecodeVariables parses stored project variables, tolerating empty/invalid JSON.
func DecodeVariables(raw datatypes.JSON) map[string]string {
	vars := map[string]string{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &vars)
	}
	return vars
}

// The *Owner methods return the owning user's ID, or uuid.Nil when the
// resource does not exist.

func (r *GormProjectRepository) ProjectOwner(ctx context.Context, projectID uuid.UUID) (uuid.UUID, error) {
	return r.scanOwner(ctx, `SELECT owner_id FROM projects WHERE id = ?`, projectID)
}

func (r *GormProjectRepository) SchemaOwner(ctx context.Context, schemaID uuid.UUID) (uuid.UUID, error) {
	return r.scanOwner(ctx, `
		SELECT p.owner_id FROM schemas s
		JOIN projects p ON p.id = s.project_id
		WHERE s.id = ?`, schemaID)
}

func (r *GormProjectRepository) EndpointOwner(ctx context.Context, endpointID uuid.UUID) (uuid.UUID, error) {
	return r.scanOwner(ctx, `
		SELECT p.owner_id FROM endpoints e
		JOIN schemas s ON s.id = e.schema_id
		JOIN projects p ON p.id = s.project_id
		WHERE e.id = ?`, endpointID)
}

func (r *GormProjectRepository) RunOwner(ctx context.Context, runID uuid.UUID) (uuid.UUID, error) {
	return r.scanOwner(ctx, `
		SELECT p.owner_id FROM runs r
		JOIN schemas s ON s.id = r.schema_id
		JOIN projects p ON p.id = s.project_id
		WHERE r.id = ?`, runID)
}

func (r *GormProjectRepository) scanOwner(ctx context.Context, query string, id uuid.UUID) (uuid.UUID, error) {
	var owners []uuid.UUID
	if err := r.db.WithContext(ctx).Raw(query, id).Scan(&owners).Error; err != nil {
		return uuid.Nil, fmt.Errorf("lookup owner: %w", err)
	}
	if len(owners) == 0 {
		return uuid.Nil, nil
	}
	return owners[0], nil
}
