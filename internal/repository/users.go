package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/UjjwalVandur/TestBud/internal/apikey"
	"github.com/UjjwalVandur/TestBud/internal/models"
)

// UserRepository defines persistence operations for users and their credentials.
type UserRepository interface {
	FindUserIDByAPIKey(ctx context.Context, plaintextKey string) (uuid.UUID, error)
	FindUserIDByClerkID(ctx context.Context, clerkID string) (uuid.UUID, error)
	CreateClerkUser(ctx context.Context, clerkID, email string) (uuid.UUID, error)
}

// GormUserRepository implements UserRepository via GORM.
type GormUserRepository struct {
	db *gorm.DB
}

// NewGormUserRepository creates a new GormUserRepository.
func NewGormUserRepository(db *gorm.DB) *GormUserRepository {
	return &GormUserRepository{db: db}
}

// FindUserIDByAPIKey hashes the presented key and returns the owning user's ID
// for an active (non-revoked) key, or uuid.Nil if no such key exists.
func (r *GormUserRepository) FindUserIDByAPIKey(ctx context.Context, plaintextKey string) (uuid.UUID, error) {
	if plaintextKey == "" {
		return uuid.Nil, nil
	}
	var key models.APIKey
	err := r.db.WithContext(ctx).
		Select("id", "user_id", "last_used_at").
		Where("key_hash = ? AND revoked_at IS NULL", apikey.Hash(plaintextKey)).
		First(&key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find api key: %w", err)
	}

	// Record usage at most once a minute to avoid a write on every request.
	now := time.Now().UTC()
	if key.LastUsedAt == nil || now.Sub(*key.LastUsedAt) > time.Minute {
		if err := r.db.WithContext(ctx).Model(&models.APIKey{}).
			Where("id = ?", key.ID).
			Update("last_used_at", now).Error; err != nil {
			return uuid.Nil, fmt.Errorf("touch api key: %w", err)
		}
	}
	return key.UserID, nil
}

// FindUserIDByClerkID returns the user ID linked to a Clerk user, or uuid.Nil.
func (r *GormUserRepository) FindUserIDByClerkID(ctx context.Context, clerkID string) (uuid.UUID, error) {
	var user models.User
	err := r.db.WithContext(ctx).Select("id").Where("clerk_id = ?", clerkID).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find user by clerk id: %w", err)
	}
	return user.ID, nil
}

// CreateClerkUser provisions a user for a Clerk identity. It is safe under
// concurrent first requests: if another request created the user first, the
// existing ID is returned.
func (r *GormUserRepository) CreateClerkUser(ctx context.Context, clerkID, email string) (uuid.UUID, error) {
	user := models.User{ClerkID: clerkID, Email: email}
	err := r.db.WithContext(ctx).Create(&user).Error
	if err == nil {
		return user.ID, nil
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		id, findErr := r.FindUserIDByClerkID(ctx, clerkID)
		if findErr != nil {
			return uuid.Nil, findErr
		}
		if id != uuid.Nil {
			return id, nil
		}
		return uuid.Nil, fmt.Errorf("create user: email %q already belongs to another account", email)
	}
	return uuid.Nil, fmt.Errorf("create user: %w", err)
}
