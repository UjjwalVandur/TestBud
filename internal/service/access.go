package service

import (
	"context"

	"github.com/google/uuid"
)

// Limits are per-account usage caps. They keep one account from exhausting a
// free-tier deployment (Neon 512MB, a single small API instance).
type Limits struct {
	MaxProjectsPerUser    int
	MaxSchemasPerProject  int
	MaxEndpointsPerSchema int
	MaxTestCasesPerRun    int
	MaxRunsPerUserPerDay  int
	MaxTargetsPerProject  int
	MaxAPIKeysPerUser     int
}

// DefaultLimits returns the limits used in production.
func DefaultLimits() Limits {
	return Limits{
		MaxProjectsPerUser:    10,
		MaxSchemasPerProject:  50,
		MaxEndpointsPerSchema: 500,
		MaxTestCasesPerRun:    5000,
		MaxRunsPerUserPerDay:  50,
		MaxTargetsPerProject:  10,
		MaxAPIKeysPerUser:     10,
	}
}

// OwnershipLookup resolves the owning user of project-scoped resources.
// Each method returns uuid.Nil when the resource does not exist.
type OwnershipLookup interface {
	ProjectOwner(ctx context.Context, projectID uuid.UUID) (uuid.UUID, error)
	SchemaOwner(ctx context.Context, schemaID uuid.UUID) (uuid.UUID, error)
	EndpointOwner(ctx context.Context, endpointID uuid.UUID) (uuid.UUID, error)
	RunOwner(ctx context.Context, runID uuid.UUID) (uuid.UUID, error)
}

// Access enforces tenant isolation: a user may only touch resources in
// projects they own. A resource owned by someone else is reported exactly
// like a missing one (404), so IDs of other tenants' data cannot be probed.
type Access struct {
	lookup OwnershipLookup
}

func NewAccess(lookup OwnershipLookup) Access {
	return Access{lookup: lookup}
}

func (a Access) Project(ctx context.Context, userID, projectID uuid.UUID) error {
	return a.check(ctx, userID, projectID, "project", a.lookup.ProjectOwner)
}

func (a Access) Schema(ctx context.Context, userID, schemaID uuid.UUID) error {
	return a.check(ctx, userID, schemaID, "schema", a.lookup.SchemaOwner)
}

func (a Access) Endpoint(ctx context.Context, userID, endpointID uuid.UUID) error {
	return a.check(ctx, userID, endpointID, "endpoint", a.lookup.EndpointOwner)
}

func (a Access) Run(ctx context.Context, userID, runID uuid.UUID) error {
	return a.check(ctx, userID, runID, "run", a.lookup.RunOwner)
}

func (a Access) check(
	ctx context.Context,
	userID, id uuid.UUID,
	what string,
	owner func(context.Context, uuid.UUID) (uuid.UUID, error),
) error {
	if a.lookup == nil || userID == uuid.Nil || id == uuid.Nil {
		return NotFound(what)
	}
	ownerID, err := owner(ctx, id)
	if err != nil {
		return err
	}
	if ownerID == uuid.Nil || ownerID != userID {
		return NotFound(what)
	}
	return nil
}
