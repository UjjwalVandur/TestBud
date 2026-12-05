package service

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/apikey"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/repository"
)

const maxAPIKeyNameLen = 64

// APIKeyItem describes a key without its secret.
type APIKeyItem struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Prefix     string    `json:"prefix"`
	CreatedAt  string    `json:"created_at"`
	LastUsedAt *string   `json:"last_used_at"`
}

// CreatedAPIKey is returned once at creation and includes the plaintext key.
type CreatedAPIKey struct {
	APIKeyItem
	Key string `json:"key"`
}

// APIKeyService manages the authenticated user's API keys.
type APIKeyService struct {
	repo   repository.APIKeyRepository
	limits Limits
}

func NewAPIKeyService(repo repository.APIKeyRepository, limits Limits) *APIKeyService {
	return &APIKeyService{repo: repo, limits: limits}
}

func (s *APIKeyService) CreateAPIKey(ctx context.Context, userID uuid.UUID, name string) (CreatedAPIKey, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "API key"
	}
	if utf8.RuneCountInString(name) > maxAPIKeyNameLen {
		return CreatedAPIKey{}, Invalid("key name must be at most %d characters", maxAPIKeyNameLen)
	}

	count, err := s.repo.CountActiveAPIKeys(ctx, userID)
	if err != nil {
		return CreatedAPIKey{}, err
	}
	if int(count) >= s.limits.MaxAPIKeysPerUser {
		return CreatedAPIKey{}, QuotaExceeded("api_key_limit", fmt.Sprintf("API key limit reached (%d); revoke an existing key first", s.limits.MaxAPIKeysPerUser))
	}

	gen, err := apikey.Generate()
	if err != nil {
		return CreatedAPIKey{}, err
	}
	key := &models.APIKey{
		UserID:  userID,
		Name:    name,
		Prefix:  gen.DisplayPrefix,
		KeyHash: gen.Hash,
	}
	if err := s.repo.CreateAPIKey(ctx, key); err != nil {
		return CreatedAPIKey{}, err
	}
	return CreatedAPIKey{APIKeyItem: toAPIKeyItem(*key), Key: gen.Plaintext}, nil
}

func (s *APIKeyService) ListAPIKeys(ctx context.Context, userID uuid.UUID) ([]APIKeyItem, error) {
	keys, err := s.repo.ListAPIKeys(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]APIKeyItem, 0, len(keys))
	for _, k := range keys {
		items = append(items, toAPIKeyItem(k))
	}
	return items, nil
}

func (s *APIKeyService) RevokeAPIKey(ctx context.Context, userID, keyID uuid.UUID) error {
	ok, err := s.repo.RevokeAPIKey(ctx, userID, keyID)
	if err != nil {
		return err
	}
	if !ok {
		return NotFound("api_key")
	}
	return nil
}

func toAPIKeyItem(k models.APIKey) APIKeyItem {
	item := APIKeyItem{ID: k.ID, Name: k.Name, Prefix: k.Prefix, CreatedAt: formatTime(k.CreatedAt)}
	if k.LastUsedAt != nil {
		s := formatTime(*k.LastUsedAt)
		item.LastUsedAt = &s
	}
	return item
}

// apiTimeFormat is RFC 3339 with millisecond precision, so clients can show
// accurate durations for sub-second runs.
const apiTimeFormat = "2006-01-02T15:04:05.000Z07:00"

// formatTime renders timestamps consistently across all API responses.
func formatTime(t time.Time) string {
	return t.UTC().Format(apiTimeFormat)
}
