package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/service"
)

// APIKeyService is the interface the API key handler uses.
type APIKeyService interface {
	CreateAPIKey(ctx context.Context, userID uuid.UUID, name string) (service.CreatedAPIKey, error)
	ListAPIKeys(ctx context.Context, userID uuid.UUID) ([]service.APIKeyItem, error)
	RevokeAPIKey(ctx context.Context, userID, keyID uuid.UUID) error
}

// APIKeyHandler serves the caller's API key management endpoints.
type APIKeyHandler struct {
	service APIKeyService
}

func NewAPIKeyHandler(svc APIKeyService) *APIKeyHandler {
	return &APIKeyHandler{service: svc}
}

type createAPIKeyRequest struct {
	Name string `json:"name"`
}

// Create issues a new key. The plaintext key is only ever returned here.
//
//	POST /api/keys {"name": "CI"}
func (h *APIKeyHandler) Create(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	var req createAPIKeyRequest
	if !bindJSON(c, &req) {
		return
	}
	key, err := h.service.CreateAPIKey(c.Request.Context(), userID, req.Name)
	if err != nil {
		respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, key)
}

// List returns the caller's active keys (without secrets).
//
//	GET /api/keys
func (h *APIKeyHandler) List(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	keys, err := h.service.ListAPIKeys(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, keys)
}

// Revoke revokes one of the caller's keys.
//
//	DELETE /api/keys/:id
func (h *APIKeyHandler) Revoke(c *gin.Context) {
	userID, ok := requireUser(c)
	if !ok {
		return
	}
	keyID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	if err := h.service.RevokeAPIKey(c.Request.Context(), userID, keyID); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
