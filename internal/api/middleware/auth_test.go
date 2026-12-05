package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

type stubLookup struct {
	apiKeyUser uuid.UUID
	clerkUser  uuid.UUID
	createdID  uuid.UUID
	err        error

	clerkLookups atomic.Int32
	creates      atomic.Int32
	lastEmail    string
}

func (s *stubLookup) FindUserIDByAPIKey(_ context.Context, _ string) (uuid.UUID, error) {
	return s.apiKeyUser, s.err
}

func (s *stubLookup) FindUserIDByClerkID(_ context.Context, _ string) (uuid.UUID, error) {
	s.clerkLookups.Add(1)
	return s.clerkUser, s.err
}

func (s *stubLookup) CreateClerkUser(_ context.Context, _ string, email string) (uuid.UUID, error) {
	s.creates.Add(1)
	s.lastEmail = email
	return s.createdID, s.err
}

type stubClerk struct {
	subject  string
	err      error
	email    string
	emailErr error
}

func (s stubClerk) VerifySession(_ context.Context, _ string) (string, error) {
	return s.subject, s.err
}

func (s stubClerk) PrimaryEmail(_ context.Context, _ string) (string, error) {
	return s.email, s.emailErr
}

func newAuthRouter(t *testing.T, lookup UserLookup, clerk ClerkVerifier, wantUser uuid.UUID) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(AuthMiddleware(lookup, clerk))
	r.GET("/test", func(c *gin.Context) {
		if got := AuthenticatedUserID(c.Request.Context()); got != wantUser {
			t.Errorf("AuthenticatedUserID = %v, want %v", got, wantUser)
		}
		c.Status(http.StatusOK)
	})
	return r
}

func do(r http.Handler, headers map[string]string) int {
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code
}

func TestAuthMiddleware_MissingCredentials(t *testing.T) {
	r := newAuthRouter(t, &stubLookup{apiKeyUser: uuid.New()}, stubClerk{}, uuid.Nil)
	if code := do(r, nil); code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", code)
	}
}

func TestAuthMiddleware_APIKey(t *testing.T) {
	id := uuid.New()
	r := newAuthRouter(t, &stubLookup{apiKeyUser: id}, nil, id)
	if code := do(r, map[string]string{"X-API-Key": "tb_valid"}); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
}

func TestAuthMiddleware_InvalidAPIKeyDoesNotFallBackToBearer(t *testing.T) {
	r := newAuthRouter(t, &stubLookup{apiKeyUser: uuid.Nil, clerkUser: uuid.New()}, stubClerk{subject: "user_1"}, uuid.Nil)
	code := do(r, map[string]string{"X-API-Key": "bad", "Authorization": "Bearer good"})
	if code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", code)
	}
}

func TestAuthMiddleware_LookupError(t *testing.T) {
	r := newAuthRouter(t, &stubLookup{err: context.DeadlineExceeded}, nil, uuid.Nil)
	if code := do(r, map[string]string{"X-API-Key": "k"}); code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", code)
	}
}

func TestAuthMiddleware_BearerWithoutClerkConfigured(t *testing.T) {
	r := newAuthRouter(t, &stubLookup{}, nil, uuid.Nil)
	if code := do(r, map[string]string{"Authorization": "Bearer x"}); code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", code)
	}
}

func TestAuthMiddleware_BearerInvalidToken(t *testing.T) {
	r := newAuthRouter(t, &stubLookup{}, stubClerk{err: errors.New("bad sig")}, uuid.Nil)
	if code := do(r, map[string]string{"Authorization": "Bearer x"}); code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", code)
	}
}

func TestAuthMiddleware_BearerExistingUserIsCached(t *testing.T) {
	id := uuid.New()
	lookup := &stubLookup{clerkUser: id}
	r := newAuthRouter(t, lookup, stubClerk{subject: "user_1"}, id)
	for i := 0; i < 3; i++ {
		if code := do(r, map[string]string{"Authorization": "Bearer tok"}); code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i, code)
		}
	}
	if n := lookup.clerkLookups.Load(); n != 1 {
		t.Fatalf("clerk user DB lookups = %d, want 1 (cached afterwards)", n)
	}
	if n := lookup.creates.Load(); n != 0 {
		t.Fatalf("creates = %d, want 0 for an existing user", n)
	}
}

func TestAuthMiddleware_BearerProvisionsNewUser(t *testing.T) {
	id := uuid.New()
	lookup := &stubLookup{clerkUser: uuid.Nil, createdID: id}
	r := newAuthRouter(t, lookup, stubClerk{subject: "user_2", email: "dev@example.com"}, id)
	if code := do(r, map[string]string{"Authorization": "Bearer tok"}); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if lookup.creates.Load() != 1 || lookup.lastEmail != "dev@example.com" {
		t.Fatalf("creates = %d email = %q, want 1 and dev@example.com", lookup.creates.Load(), lookup.lastEmail)
	}
}

func TestAuthMiddleware_BearerEmailFallback(t *testing.T) {
	id := uuid.New()
	lookup := &stubLookup{clerkUser: uuid.Nil, createdID: id}
	r := newAuthRouter(t, lookup, stubClerk{subject: "user_3", emailErr: errors.New("clerk down")}, id)
	if code := do(r, map[string]string{"Authorization": "Bearer tok"}); code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if lookup.lastEmail != "user_3@users.testbud.invalid" {
		t.Fatalf("fallback email = %q", lookup.lastEmail)
	}
}

func TestUserRateLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userA, userB := uuid.New(), uuid.New()
	r := gin.New()
	r.Use(func(c *gin.Context) {
		id := userA
		if c.GetHeader("X-User") == "b" {
			id = userB
		}
		c.Request = c.Request.WithContext(WithUserID(c.Request.Context(), id))
		c.Next()
	})
	r.Use(UserRateLimit(RateLimitConfig{Rate: rate.Every(1e9 * 3600), Burst: 2}))
	r.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	for i, want := range []int{200, 200, 429} {
		if code := do(r, nil); code != want {
			t.Fatalf("user A request %d: status = %d, want %d", i, code, want)
		}
	}
	if code := do(r, map[string]string{"X-User": "b"}); code != http.StatusOK {
		t.Fatalf("user B must have an independent bucket, got %d", code)
	}
}
