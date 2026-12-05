package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/repository"
)

// fakeProjects is a ProjectRepository/OwnershipLookup double. Every resource
// is reported as owned by `owner` (uuid.Nil = resource does not exist).
type fakeProjects struct {
	owner       uuid.UUID
	variables   map[string]string
	err         error
	schemaCount int64
	projects    []models.Project
	created     []*models.Project
	createErr   error
}

var _ repository.ProjectRepository = (*fakeProjects)(nil)

func (f *fakeProjects) CreateProject(_ context.Context, p *models.Project) error {
	if f.createErr != nil {
		return f.createErr
	}
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	f.created = append(f.created, p)
	return nil
}

func (f *fakeProjects) ListProjectsByOwner(_ context.Context, _ uuid.UUID) ([]models.Project, error) {
	return f.projects, f.err
}

func (f *fakeProjects) FindProjectByID(_ context.Context, id uuid.UUID) (*models.Project, error) {
	for i := range f.projects {
		if f.projects[i].ID == id {
			return &f.projects[i], nil
		}
	}
	return nil, f.err
}

func (f *fakeProjects) CountProjectsByOwner(_ context.Context, _ uuid.UUID) (int64, error) {
	return int64(len(f.projects)), f.err
}

func (f *fakeProjects) CountSchemasInProject(_ context.Context, _ uuid.UUID) (int64, error) {
	return f.schemaCount, f.err
}

func (f *fakeProjects) UpdateProjectVariables(_ context.Context, _ uuid.UUID, vars map[string]string) error {
	f.variables = vars
	return f.err
}

func (f *fakeProjects) ProjectVariables(context.Context, uuid.UUID) (map[string]string, error) {
	if f.variables == nil {
		return map[string]string{}, f.err
	}
	return f.variables, f.err
}

func (f *fakeProjects) ProjectOwner(context.Context, uuid.UUID) (uuid.UUID, error) {
	return f.owner, f.err
}

func (f *fakeProjects) SchemaOwner(context.Context, uuid.UUID) (uuid.UUID, error) {
	return f.owner, f.err
}

func (f *fakeProjects) EndpointOwner(context.Context, uuid.UUID) (uuid.UUID, error) {
	return f.owner, f.err
}

func (f *fakeProjects) RunOwner(context.Context, uuid.UUID) (uuid.UUID, error) {
	return f.owner, f.err
}

// ownedBy returns an ownership double where every resource belongs to userID.
func ownedBy(userID uuid.UUID) *fakeProjects { return &fakeProjects{owner: userID} }

func kindOf(err error) ErrorKind {
	if e := AsError(err); e != nil {
		return e.Kind
	}
	return KindInternal
}
