package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type contextKey string

const userIDKey contextKey = "authenticated_user_id"

const clerkUserCacheTTL = 10 * time.Minute

// UserLookup resolves credentials to TestBud user IDs.
type UserLookup interface {
	// FindUserIDByAPIKey returns uuid.Nil if the key is unknown or revoked.
	FindUserIDByAPIKey(ctx context.Context, apiKey string) (uuid.UUID, error)
	// FindUserIDByClerkID returns uuid.Nil if no user is linked to clerkID.
	FindUserIDByClerkID(ctx context.Context, clerkID string) (uuid.UUID, error)
	CreateClerkUser(ctx context.Context, clerkID, email string) (uuid.UUID, error)
}

// ClerkVerifier verifies Clerk session tokens (see ClerkJWTVerifier).
type ClerkVerifier interface {
	VerifySession(ctx context.Context, token string) (clerkUserID string, err error)
	PrimaryEmail(ctx context.Context, clerkUserID string) (string, error)
}

// AuthMiddleware authenticates requests with either:
//   - X-API-Key: <key>          (CLI / programmatic access), or
//   - Authorization: Bearer JWT (Clerk session, web dashboard).
//
// When an X-API-Key header is present it is the only credential considered.
// clerk may be nil, in which case Bearer tokens are rejected.
func AuthMiddleware(lookup UserLookup, clerk ClerkVerifier) gin.HandlerFunc {
	cache := newTTLCache(clerkUserCacheTTL)

	return func(c *gin.Context) {
		ctx := c.Request.Context()

		if apiKey := c.GetHeader("X-API-Key"); apiKey != "" {
			userID, err := lookup.FindUserIDByAPIKey(ctx, apiKey)
			if err != nil {
				slog.Default().Error("api key lookup failed", "error", err)
				abortAuth(c, http.StatusInternalServerError, "authentication lookup failed", "internal_error")
				return
			}
			if userID == uuid.Nil {
				abortAuth(c, http.StatusUnauthorized, "invalid or revoked API key", "invalid_api_key")
				return
			}
			setUser(c, userID)
			return
		}

		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok || strings.TrimSpace(token) == "" || clerk == nil {
			abortAuth(c, http.StatusUnauthorized, "missing or invalid authentication credentials", "unauthenticated")
			return
		}

		clerkID, err := clerk.VerifySession(ctx, strings.TrimSpace(token))
		if err != nil {
			abortAuth(c, http.StatusUnauthorized, "invalid or expired session token", "invalid_session")
			return
		}

		if userID, ok := cache.get(clerkID); ok {
			setUser(c, userID)
			return
		}

		userID, err := lookup.FindUserIDByClerkID(ctx, clerkID)
		if err != nil {
			slog.Default().Error("clerk user lookup failed", "error", err)
			abortAuth(c, http.StatusInternalServerError, "authentication lookup failed", "internal_error")
			return
		}
		if userID == uuid.Nil {
			// First request from this Clerk user: provision a TestBud user.
			email, err := clerk.PrimaryEmail(ctx, clerkID)
			if err != nil {
				slog.Default().Warn("could not fetch clerk email; using placeholder", "error", err)
				email = clerkID + "@users.testbud.invalid"
			}
			userID, err = lookup.CreateClerkUser(ctx, clerkID, email)
			if err != nil {
				slog.Default().Error("provision clerk user failed", "error", err)
				abortAuth(c, http.StatusInternalServerError, "failed to provision user", "internal_error")
				return
			}
		}
		cache.set(clerkID, userID)
		setUser(c, userID)
	}
}

func setUser(c *gin.Context, userID uuid.UUID) {
	ctx := context.WithValue(c.Request.Context(), userIDKey, userID)
	c.Request = c.Request.WithContext(ctx)
	c.Next()
}

func abortAuth(c *gin.Context, status int, msg, code string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg, "code": code})
}

// AuthenticatedUserID extracts the authenticated user ID from the request context.
// Returns uuid.Nil if the context does not contain a user ID (e.g., unauthenticated route).
func AuthenticatedUserID(ctx context.Context) uuid.UUID {
	id, _ := ctx.Value(userIDKey).(uuid.UUID)
	return id
}

// WithUserID returns a context carrying userID, for tests and internal callers.
func WithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// ttlCache is a tiny concurrency-safe string→UUID cache with expiry.
type ttlCache struct {
	ttl   time.Duration
	mu    sync.Mutex
	items map[string]ttlEntry
}

type ttlEntry struct {
	value   uuid.UUID
	expires time.Time
}

func newTTLCache(ttl time.Duration) *ttlCache {
	return &ttlCache{ttl: ttl, items: map[string]ttlEntry{}}
}

func (t *ttlCache) get(key string) (uuid.UUID, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.items[key]
	if !ok || time.Now().After(e.expires) {
		delete(t.items, key)
		return uuid.Nil, false
	}
	return e.value, true
}

func (t *ttlCache) set(key string, value uuid.UUID) {
	t.mu.Lock()
	defer t.mu.Unlock()
	// Bound memory: entries are tiny, but drop everything if it ever grows large.
	if len(t.items) > 10000 {
		t.items = map[string]ttlEntry{}
	}
	t.items[key] = ttlEntry{value: value, expires: time.Now().Add(t.ttl)}
}
