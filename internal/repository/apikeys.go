package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/UjjwalVandur/TestBud/internal/models"
)

// APIKeyRepository manages a user's hashed API keys.
type APIKeyRepository interface {
	CreateAPIKey(ctx context.Context, key *models.APIKey) error
	ListAPIKeys(ctx context.Context, userID uuid.UUID) ([]models.APIKey, error)
	CountActiveAPIKeys(ctx context.Context, userID uuid.UUID) (int64, error)
	// RevokeAPIKey revokes the key if it belongs to userID; returns false if no such active key.
	RevokeAPIKey(ctx context.Context, userID, keyID uuid.UUID) (bool, error)
}

type GormAPIKeyRepository struct {
	db *gorm.DB
}

func NewGormAPIKeyRepository(db *gorm.DB) *GormAPIKeyRepository {
	return &GormAPIKeyRepository{db: db}
}

func (r *GormAPIKeyRepository) CreateAPIKey(ctx context.Context, key *models.APIKey) error {
	if err := r.db.WithContext(ctx).Create(key).Error; err != nil {
		return fmt.Errorf("create api key: %w", err)
	}
	return nil
}

// ListAPIKeys returns the user's active keys, newest first.
func (r *GormAPIKeyRepository) ListAPIKeys(ctx context.Context, userID uuid.UUID) ([]models.APIKey, error) {
	var keys []models.APIKey
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Order("created_at DESC").
		Find(&keys).Error; err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	return keys, nil
}

func (r *GormAPIKeyRepository) CountActiveAPIKeys(ctx context.Context, userID uuid.UUID) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.APIKey{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count api keys: %w", err)
	}
	return n, nil
}

func (r *GormAPIKeyRepository) RevokeAPIKey(ctx context.Context, userID, keyID uuid.UUID) (bool, error) {
	res := r.db.WithContext(ctx).Model(&models.APIKey{}).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL", keyID, userID).
		Update("revoked_at", time.Now().UTC())
	if res.Error != nil {
		return false, fmt.Errorf("revoke api key: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}
