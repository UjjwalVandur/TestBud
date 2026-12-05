package handlers

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/api/middleware"
)

// testUserID is the authenticated user injected by authed().
var testUserID = uuid.New()

// authed attaches testUserID to the request context, as AuthMiddleware would.
func authed(r *http.Request) *http.Request {
	return r.WithContext(middleware.WithUserID(r.Context(), testUserID))
}

// fakeUserLookup stubs middleware.UserLookup: every credential maps to userID.
type fakeUserLookup struct {
	userID uuid.UUID
}

func (f fakeUserLookup) FindUserIDByAPIKey(context.Context, string) (uuid.UUID, error) {
	return f.userID, nil
}

func (f fakeUserLookup) FindUserIDByClerkID(context.Context, string) (uuid.UUID, error) {
	return f.userID, nil
}

func (f fakeUserLookup) CreateClerkUser(context.Context, string, string) (uuid.UUID, error) {
	return f.userID, nil
}
