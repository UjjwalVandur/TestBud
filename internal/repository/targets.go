package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/UjjwalVandur/TestBud/internal/models"
)

// TargetRepository persists target-domain ownership verifications.
type TargetRepository interface {
	CreateTarget(ctx context.Context, target *models.TargetDomain) error
	ListTargets(ctx context.Context, projectID uuid.UUID) ([]models.TargetDomain, error)
	FindTarget(ctx context.Context, projectID uuid.UUID, host string) (*models.TargetDomain, error)
	FindTargetByID(ctx context.Context, projectID, targetID uuid.UUID) (*models.TargetDomain, error)
	MarkTargetVerified(ctx context.Context, targetID uuid.UUID, at time.Time) error
	CountTargets(ctx context.Context, projectID uuid.UUID) (int64, error)
}

type GormTargetRepository struct {
	db *gorm.DB
}

func NewGormTargetRepository(db *gorm.DB) *GormTargetRepository {
	return &GormTargetRepository{db: db}
}

func (r *GormTargetRepository) CreateTarget(ctx context.Context, target *models.TargetDomain) error {
	if err := r.db.WithContext(ctx).Create(target).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrDuplicate
		}
		return fmt.Errorf("create target: %w", err)
	}
	return nil
}

func (r *GormTargetRepository) ListTargets(ctx context.Context, projectID uuid.UUID) ([]models.TargetDomain, error) {
	var targets []models.TargetDomain
	if err := r.db.WithContext(ctx).
		Where("project_id = ?", projectID).
		Order("created_at ASC").
		Find(&targets).Error; err != nil {
		return nil, fmt.Errorf("list targets: %w", err)
	}
	return targets, nil
}

// FindTarget returns nil, nil if the project has no record for host.
func (r *GormTargetRepository) FindTarget(ctx context.Context, projectID uuid.UUID, host string) (*models.TargetDomain, error) {
	return r.first(ctx, "project_id = ? AND host = ?", projectID, host)
}

// FindTargetByID returns nil, nil if the target does not exist in the project.
func (r *GormTargetRepository) FindTargetByID(ctx context.Context, projectID, targetID uuid.UUID) (*models.TargetDomain, error) {
	return r.first(ctx, "project_id = ? AND id = ?", projectID, targetID)
}

func (r *GormTargetRepository) MarkTargetVerified(ctx context.Context, targetID uuid.UUID, at time.Time) error {
	if err := r.db.WithContext(ctx).Model(&models.TargetDomain{}).
		Where("id = ?", targetID).
		Update("verified_at", at).Error; err != nil {
		return fmt.Errorf("mark target verified: %w", err)
	}
	return nil
}

func (r *GormTargetRepository) CountTargets(ctx context.Context, projectID uuid.UUID) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.TargetDomain{}).
		Where("project_id = ?", projectID).
		Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count targets: %w", err)
	}
	return n, nil
}

func (r *GormTargetRepository) first(ctx context.Context, query string, args ...any) (*models.TargetDomain, error) {
	var target models.TargetDomain
	err := r.db.WithContext(ctx).Where(query, args...).First(&target).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find target: %w", err)
	}
	return &target, nil
}
