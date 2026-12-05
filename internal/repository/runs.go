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

var activeStatuses = []models.RunStatus{models.RunStatusQueued, models.RunStatusRunning}

// RunRepository persists execution runs.
type RunRepository interface {
	CreateRun(ctx context.Context, run *models.Run) error
	// MarkRunStarted moves a queued run to running.
	MarkRunStarted(ctx context.Context, runID uuid.UUID, at time.Time) error
	// UpdateRunProgress records interim counts while a run executes.
	UpdateRunProgress(ctx context.Context, runID uuid.UUID, passed, failed, skipped int) error
	FinishRun(ctx context.Context, run *models.Run) error
	FindRunByID(ctx context.Context, id uuid.UUID) (*models.Run, error)
	// ListRunsBySchema returns runs newest first; when before is set, only
	// runs queued strictly before it (cursor pagination).
	ListRunsBySchema(ctx context.Context, schemaID uuid.UUID, before *time.Time, limit int) ([]models.Run, error)
	CountRunsByUserSince(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error)
	HasActiveRun(ctx context.Context, userID uuid.UUID) (bool, error)
	// FailInterruptedRuns marks every queued/running run as failed. Called at
	// boot: runs execute in-process, so any active run was interrupted.
	FailInterruptedRuns(ctx context.Context, reason string) (int64, error)
	DeleteRunsBefore(ctx context.Context, before time.Time) (int64, error)
}

type GormRunRepository struct {
	db *gorm.DB
}

func NewGormRunRepository(db *gorm.DB) *GormRunRepository {
	return &GormRunRepository{db: db}
}

// CreateRun inserts a run. It returns ErrDuplicate if the user already has an
// active run (enforced by a partial unique index).
func (r *GormRunRepository) CreateRun(ctx context.Context, run *models.Run) error {
	if err := r.db.WithContext(ctx).Create(run).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrDuplicate
		}
		return fmt.Errorf("create run: %w", err)
	}
	return nil
}

func (r *GormRunRepository) MarkRunStarted(ctx context.Context, runID uuid.UUID, at time.Time) error {
	if err := r.db.WithContext(ctx).Model(&models.Run{}).
		Where("id = ? AND status = ?", runID, models.RunStatusQueued).
		Updates(map[string]any{"status": models.RunStatusRunning, "started_at": at}).Error; err != nil {
		return fmt.Errorf("mark run started: %w", err)
	}
	return nil
}

func (r *GormRunRepository) UpdateRunProgress(ctx context.Context, runID uuid.UUID, passed, failed, skipped int) error {
	if err := r.db.WithContext(ctx).Model(&models.Run{}).
		Where("id = ? AND status = ?", runID, models.RunStatusRunning).
		Updates(map[string]any{"total": passed + failed, "passed": passed, "failed": failed, "skipped": skipped}).Error; err != nil {
		return fmt.Errorf("update run progress: %w", err)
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

func (r *GormRunRepository) ListRunsBySchema(ctx context.Context, schemaID uuid.UUID, before *time.Time, limit int) ([]models.Run, error) {
	q := r.db.WithContext(ctx).Where("schema_id = ?", schemaID)
	if before != nil {
		q = q.Where("queued_at < ?", *before)
	}
	var runs []models.Run
	if err := q.Order("queued_at DESC").Limit(limit).Find(&runs).Error; err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	return runs, nil
}

func (r *GormRunRepository) CountRunsByUserSince(ctx context.Context, userID uuid.UUID, since time.Time) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.Run{}).
		Where("triggered_by = ? AND queued_at >= ?", userID, since).
		Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count runs: %w", err)
	}
	return n, nil
}

func (r *GormRunRepository) HasActiveRun(ctx context.Context, userID uuid.UUID) (bool, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.Run{}).
		Where("triggered_by = ? AND status IN ?", userID, activeStatuses).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("check active runs: %w", err)
	}
	return n > 0, nil
}

func (r *GormRunRepository) FailInterruptedRuns(ctx context.Context, reason string) (int64, error) {
	res := r.db.WithContext(ctx).Model(&models.Run{}).
		Where("status IN ?", activeStatuses).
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

// DeleteRunsBefore deletes finished runs queued before the cutoff; their
// executions are removed by ON DELETE CASCADE.
func (r *GormRunRepository) DeleteRunsBefore(ctx context.Context, before time.Time) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("queued_at < ? AND status NOT IN ?", before, activeStatuses).
		Delete(&models.Run{})
	if res.Error != nil {
		return 0, fmt.Errorf("delete old runs: %w", res.Error)
	}
	return res.RowsAffected, nil
}
