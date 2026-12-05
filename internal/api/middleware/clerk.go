package middleware

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwks"
	"github.com/clerk/clerk-sdk-go/v2/jwt"
	"github.com/clerk/clerk-sdk-go/v2/user"
)

const jwkCacheTTL = time.Hour

// ClerkJWTVerifier verifies Clerk session JWTs locally. Signing keys (JWKS)
// are fetched from Clerk once per key ID and cached, so a normal request makes
// no network call to Clerk.
type ClerkJWTVerifier struct {
	jwksClient        *jwks.Client
	userClient        *user.Client
	authorizedParties map[string]bool

	mu   sync.Mutex
	keys map[string]cachedJWK
}

type cachedJWK struct {
	key     *clerk.JSONWebKey
	expires time.Time
}

// NewClerkVerifier builds a verifier from the Clerk secret key. When
// authorizedParties is non-empty, the token's "azp" claim (the frontend
// origin that minted it) must be one of them.
func NewClerkVerifier(secretKey string, authorizedParties []string) *ClerkJWTVerifier {
	cfg := &clerk.ClientConfig{BackendConfig: clerk.BackendConfig{Key: clerk.String(secretKey)}}
	parties := make(map[string]bool, len(authorizedParties))
	for _, p := range authorizedParties {
		parties[p] = true
	}
	return &ClerkJWTVerifier{
		jwksClient:        jwks.NewClient(cfg),
		userClient:        user.NewClient(cfg),
		authorizedParties: parties,
		keys:              map[string]cachedJWK{},
	}
}

// VerifySession validates the token and returns the Clerk user ID (sub).
func (v *ClerkJWTVerifier) VerifySession(ctx context.Context, token string) (string, error) {
	unverified, err := jwt.Decode(ctx, &jwt.DecodeParams{Token: token})
	if err != nil {
		return "", fmt.Errorf("decode token: %w", err)
	}
	key, err := v.jwk(ctx, unverified.KeyID)
	if err != nil {
		return "", err
	}

	params := &jwt.VerifyParams{Token: token, JWK: key, Leeway: 5 * time.Second}
	if len(v.authorizedParties) > 0 {
		params.AuthorizedPartyHandler = func(azp string) bool {
			// Tokens minted without azp (e.g. backend-issued) are accepted.
			return azp == "" || v.authorizedParties[azp]
		}
	}
	claims, err := jwt.Verify(ctx, params)
	if err != nil {
		return "", fmt.Errorf("verify token: %w", err)
	}
	if claims.Subject == "" {
		return "", errors.New("token has no subject")
	}
	return claims.Subject, nil
}

// PrimaryEmail fetches the user's primary email address from Clerk. Only
// called the first time a Clerk user is seen.
func (v *ClerkJWTVerifier) PrimaryEmail(ctx context.Context, clerkUserID string) (string, error) {
	u, err := v.userClient.Get(ctx, clerkUserID)
	if err != nil {
		return "", fmt.Errorf("get clerk user: %w", err)
	}
	if u.PrimaryEmailAddressID != nil {
		for _, e := range u.EmailAddresses {
			if e != nil && e.ID == *u.PrimaryEmailAddressID {
				return e.EmailAddress, nil
			}
		}
	}
	for _, e := range u.EmailAddresses {
		if e != nil && e.EmailAddress != "" {
			return e.EmailAddress, nil
		}
	}
	return "", errors.New("clerk user has no email address")
}

func (v *ClerkJWTVerifier) jwk(ctx context.Context, keyID string) (*clerk.JSONWebKey, error) {
	if keyID == "" {
		return nil, errors.New("token has no key id")
	}
	v.mu.Lock()
	cached, ok := v.keys[keyID]
	v.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return cached.key, nil
	}

	key, err := jwt.GetJSONWebKey(ctx, &jwt.GetJSONWebKeyParams{KeyID: keyID, JWKSClient: v.jwksClient})
	if err != nil {
		return nil, fmt.Errorf("fetch signing key: %w", err)
	}
	v.mu.Lock()
	v.keys[keyID] = cachedJWK{key: key, expires: time.Now().Add(jwkCacheTTL)}
	v.mu.Unlock()
	return key, nil
}
