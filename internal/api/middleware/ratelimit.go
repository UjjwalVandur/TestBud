package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

// RateLimitConfig is a token bucket: Rate requests/second refilled, up to Burst.
type RateLimitConfig struct {
	Rate  rate.Limit
	Burst int
}

// UserRateLimit limits requests per authenticated user. It must run after
// AuthMiddleware. State is in-memory, which is correct for the single API
// instance this project runs on; a multi-instance deployment would need a
// shared store.
func UserRateLimit(cfg RateLimitConfig) gin.HandlerFunc {
	limiters := newKeyedLimiter(cfg)
	return func(c *gin.Context) {
		userID := AuthenticatedUserID(c.Request.Context())
		if userID == uuid.Nil {
			c.Next()
			return
		}
		if !limiters.allow(userID.String()) {
			c.Header("Retry-After", "1")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "too many requests, slow down",
				"code":  "rate_limited",
			})
			return
		}
		c.Next()
	}
}

type keyedLimiter struct {
	cfg      RateLimitConfig
	mu       sync.Mutex
	limiters map[string]*limiterEntry
	lastGC   time.Time
}

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func newKeyedLimiter(cfg RateLimitConfig) *keyedLimiter {
	return &keyedLimiter{cfg: cfg, limiters: map[string]*limiterEntry{}, lastGC: time.Now()}
}

func (k *keyedLimiter) allow(key string) bool {
	now := time.Now()
	k.mu.Lock()
	defer k.mu.Unlock()

	// Drop idle limiters periodically so memory stays bounded.
	if now.Sub(k.lastGC) > 5*time.Minute {
		for key, e := range k.limiters {
			if now.Sub(e.lastSeen) > 10*time.Minute {
				delete(k.limiters, key)
			}
		}
		k.lastGC = now
	}

	e, ok := k.limiters[key]
	if !ok {
		e = &limiterEntry{limiter: rate.NewLimiter(k.cfg.Rate, k.cfg.Burst)}
		k.limiters[key] = e
	}
	e.lastSeen = now
	return e.limiter.Allow()
}
