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

// RunRepository persists execution runs.
type RunRepository interface {
	CreateRun(ctx context.Context, run *models.Run) error
	FinishRun(ctx context.Context, run *models.Run) error
	FindRunByID(ctx context.Context, id uuid.UUID) (*models.Run, error)
	ListRunsBySchema(ctx context.Context, schemaID uuid.UUID, limit int) ([]models.Run, error)
	CountRunsByUserSince(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error)
	HasRunningRun(ctx context.Context, userID uuid.UUID) (bool, error)
	// FailInterruptedRuns marks every still-"running" run as failed. Called at
	// boot: a single API instance means any running run was interrupted.
	FailInterruptedRuns(ctx context.Context, reason string) (int64, error)
	DeleteRunsBefore(ctx context.Context, before time.Time) (int64, error)
}

type GormRunRepository struct {
	db *gorm.DB
}

func NewGormRunRepository(db *gorm.DB) *GormRunRepository {
	return &GormRunRepository{db: db}
}

// CreateRun inserts a run. It returns ErrDuplicate if the user already has a
// running run (enforced by a partial unique index).
func (r *GormRunRepository) CreateRun(ctx context.Context, run *models.Run) error {
	if err := r.db.WithContext(ctx).Create(run).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrDuplicate
		}
		return fmt.Errorf("create run: %w", err)
	}
	return nil
}

func (r *GormRunRepository) FinishRun(ctx context.Context, run *models.Run) error {
	err := r.db.WithContext(ctx).Model(&models.Run{}).Where("id = ?", run.ID).Updates(map[string]any{
		"status":      run.Status,
		"total":       run.Total,
		"passed":      run.Passed,
		"failed":      run.Failed,
		"skipped":     run.Skipped,
		"error":       run.Error,
		"finished_at": run.FinishedAt,
	}).Error
	if err != nil {
		return fmt.Errorf("finish run: %w", err)
	}
	return nil
}

// FindRunByID returns nil, nil when the run does not exist.
func (r *GormRunRepository) FindRunByID(ctx context.Context, id uuid.UUID) (*models.Run, error) {
	var run models.Run
	err := r.db.WithContext(ctx).First(&run, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find run: %w", err)
	}
	return &run, nil
}

func (r *GormRunRepository) ListRunsBySchema(ctx context.Context, schemaID uuid.UUID, limit int) ([]models.Run, error) {
	var runs []models.Run
	if err := r.db.WithContext(ctx).
		Where("schema_id = ?", schemaID).
		Order("started_at DESC").
		Limit(limit).
		Find(&runs).Error; err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	return runs, nil
}

func (r *GormRunRepository) CountRunsByUserSince(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.Run{}).
		Where("triggered_by = ? AND started_at >= ?", userID, since).
		Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count runs: %w", err)
	}
	return n, nil
}

func (r *GormRunRepository) HasRunningRun(ctx context.Context, userID uuid.UUID) (bool, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.Run{}).
		Where("triggered_by = ? AND status = ?", userID, models.RunStatusRunning).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("check running runs: %w", err)
	}
	return n > 0, nil
}

func (r *GormRunRepository) FailInterruptedRuns(ctx context.Context, reason string) (int64, error) {
	res := r.db.WithContext(ctx).Model(&models.Run{}).
		Where("status = ?", models.RunStatusRunning).
		Updates(map[string]any{
			"status":      models.RunStatusFailed,
			"error":       reason,
			"finished_at": time.Now().UTC(),
		})
	if res.Error != nil {
		return 0, fmt.Errorf("fail interrupted runs: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// DeleteRunsBefore deletes finished runs started before the cutoff; their
// executions are removed by ON DELETE CASCADE.
func (r *GormRunRepository) DeleteRunsBefore(ctx context.Context, before time.Time) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("started_at < ? AND status <> ?", before, models.RunStatusRunning).
		Delete(&models.Run{})
	if res.Error != nil {
		return 0, fmt.Errorf("delete old runs: %w", res.Error)
	}
	return res.RowsAffected, nil
}
