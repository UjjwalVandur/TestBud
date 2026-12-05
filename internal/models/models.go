package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Table structure is owned by the SQL migrations in internal/database/migrations;
// the gorm tags here only describe columns for queries.

type User struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	Email     string    `gorm:"not null"`
	ClerkID   string    `gorm:"not null"`
	CreatedAt time.Time `gorm:"not null"`
}

func (u *User) BeforeCreate(_ *gorm.DB) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	return nil
}

// APIKey is a hashed credential for CLI / programmatic access. The plaintext
// key is shown to the user exactly once, at creation.
type APIKey struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey"`
	UserID     uuid.UUID  `gorm:"type:uuid;not null"`
	Name       string     `gorm:"not null"`
	Prefix     string     `gorm:"not null"`
	KeyHash    string     `gorm:"not null"`
	CreatedAt  time.Time  `gorm:"not null"`
	LastUsedAt *time.Time `gorm:""`
	RevokedAt  *time.Time `gorm:""`
}

func (APIKey) TableName() string { return "api_keys" }

func (k *APIKey) BeforeCreate(_ *gorm.DB) error {
	if k.ID == uuid.Nil {
		k.ID = uuid.New()
	}
	if k.CreatedAt.IsZero() {
		k.CreatedAt = time.Now().UTC()
	}
	return nil
}

// Project groups schema versions and verified targets. It is owned by exactly one user.
type Project struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	OwnerID   uuid.UUID `gorm:"type:uuid;not null"`
	Name      string    `gorm:"not null"`
	CreatedAt time.Time `gorm:"not null"`
	// Variables (JSON object of string→string) replace generated parameter
	// values with the same name, e.g. {"petId": "42"}.
	Variables datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'"`
}

func (p *Project) BeforeCreate(_ *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	return nil
}

// TargetDomain is a host a project has (or is trying to) prove ownership of.
type TargetDomain struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey"`
	ProjectID  uuid.UUID  `gorm:"type:uuid;not null"`
	Host       string     `gorm:"not null"`
	Token      string     `gorm:"not null"`
	VerifiedAt *time.Time `gorm:""`
	CreatedAt  time.Time  `gorm:"not null"`
}

func (t *TargetDomain) BeforeCreate(_ *gorm.DB) error {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now().UTC()
	}
	return nil
}

type Schema struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey"`
	ProjectID      uuid.UUID `gorm:"type:uuid;not null;index"`
	Version        string    `gorm:"not null"`
	RawBytes       []byte    `gorm:"type:bytea;not null"`
	SchemaHash     string    `gorm:"not null;index"`
	OpenAPIVersion string    `gorm:"not null"`
	UploadedAt     time.Time `gorm:"not null"`
	UploadedBy     uuid.UUID `gorm:"type:uuid;not null"`
	UploadedByUser User      `gorm:"foreignKey:UploadedBy;references:ID;constraint:OnDelete:RESTRICT;"`
	// GeneratorVersion is the generator.Version that produced this schema's tests.
	GeneratorVersion int `gorm:"not null;default:1"`

	Endpoints []Endpoint `gorm:"constraint:OnDelete:CASCADE;"`
}

func (s *Schema) BeforeCreate(_ *gorm.DB) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	if s.UploadedAt.IsZero() {
		s.UploadedAt = time.Now().UTC()
	}
	return nil
}

type Endpoint struct {
	ID                 uuid.UUID      `gorm:"type:uuid;primaryKey"`
	SchemaID           uuid.UUID      `gorm:"type:uuid;not null;index"`
	Method             string         `gorm:"not null"`
	Path               string         `gorm:"not null"`
	EndpointHash       string         `gorm:"not null;index"`
	AuthRequired       bool           `gorm:"not null"`
	ParametersJSON     datatypes.JSON `gorm:"type:jsonb;not null"`
	RequestSchemaJSON  datatypes.JSON `gorm:"type:jsonb;not null"`
	ResponseSchemaJSON datatypes.JSON `gorm:"type:jsonb;not null"`

	TestCases []TestCase `gorm:"constraint:OnDelete:CASCADE;"`
}

func (e *Endpoint) BeforeCreate(_ *gorm.DB) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	return nil
}

// TestCaseCategory is the enum type for test case categories.
type TestCaseCategory string

const (
	CategoryPositive TestCaseCategory = "positive"
	CategoryNegative TestCaseCategory = "negative"
	CategoryBoundary TestCaseCategory = "boundary"
	CategorySecurity TestCaseCategory = "security"
)

type TestCase struct {
	ID             uuid.UUID        `gorm:"type:uuid;primaryKey"`
	EndpointID     uuid.UUID        `gorm:"type:uuid;not null;index:idx_test_cases_endpoint_category"`
	Category       TestCaseCategory `gorm:"type:varchar(20);not null;index:idx_test_cases_endpoint_category"`
	PayloadJSON    datatypes.JSON   `gorm:"type:jsonb;not null"`
	ExpectedStatus int              `gorm:"not null"` // representative status, for display
	GeneratedAt    time.Time        `gorm:"not null"`

	RuleID string `gorm:"type:varchar(64);not null;default:''"` // e.g. NEG-MISSING-FIELD
	Name   string `gorm:"not null;default:''"`                  // human-readable case name
	// CaseKey is stable across uploads for the same endpoint+rule+variant.
	CaseKey string `gorm:"type:varchar(32);not null;default:''"`
	// ExpectationJSON is a generator.Expectation; empty for legacy cases,
	// which fall back to an exact ExpectedStatus match.
	ExpectationJSON datatypes.JSON `gorm:"type:jsonb"`

	Endpoint Endpoint `gorm:"foreignKey:EndpointID;references:ID;constraint:OnDelete:CASCADE;"`
}

func (tc *TestCase) BeforeCreate(_ *gorm.DB) error {
	if tc.ID == uuid.Nil {
		tc.ID = uuid.New()
	}
	if tc.GeneratedAt.IsZero() {
		tc.GeneratedAt = time.Now().UTC()
	}
	return nil
}

// RunStatus is the lifecycle state of a Run.
type RunStatus string

const (
	RunStatusQueued    RunStatus = "queued"
	RunStatusRunning   RunStatus = "running"
	RunStatusCompleted RunStatus = "completed"
	RunStatusFailed    RunStatus = "failed"
	RunStatusCancelled RunStatus = "cancelled"
)

// IsActive reports whether the run is still queued or executing.
func (s RunStatus) IsActive() bool {
	return s == RunStatusQueued || s == RunStatusRunning
}

// Run groups the executions produced by one execution request for a schema.
type Run struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	SchemaID    uuid.UUID `gorm:"type:uuid;not null"`
	TriggeredBy uuid.UUID `gorm:"type:uuid;not null"`
	TargetURL   string    `gorm:"not null"`
	Status      RunStatus `gorm:"type:varchar(20);not null"`
	// PlannedTotal is the number of test cases the run will execute.
	PlannedTotal int        `gorm:"not null"`
	Total        int        `gorm:"not null"`
	Passed       int        `gorm:"not null"`
	Failed       int        `gorm:"not null"`
	Skipped      int        `gorm:"not null"`
	Error        string     `gorm:"not null"`
	QueuedAt     time.Time  `gorm:"not null"`
	StartedAt    time.Time  `gorm:"not null"` // execution start (= QueuedAt until picked up)
	FinishedAt   *time.Time `gorm:""`
}

func (r *Run) BeforeCreate(_ *gorm.DB) error {
	if r.ID == uuid.Nil {
		r.ID = uuid.New()
	}
	if r.QueuedAt.IsZero() {
		r.QueuedAt = time.Now().UTC()
	}
	if r.StartedAt.IsZero() {
		r.StartedAt = r.QueuedAt
	}
	return nil
}

type Execution struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey"`
	RunID        *uuid.UUID `gorm:"type:uuid"`
	TestCaseID   uuid.UUID  `gorm:"type:uuid;not null;index"`
	ActualStatus int        `gorm:"not null"`
	ResponseMs   int64      `gorm:"not null"`
	Passed       bool       `gorm:"not null"`
	RanAt        time.Time  `gorm:"not null;index"`
	// FailureReasons is a JSON array of strings explaining a failure.
	FailureReasons datatypes.JSON `gorm:"type:jsonb"`
	// ResponseSnippet is a bounded excerpt of a failing response body.
	ResponseSnippet string `gorm:"not null;default:''"`

	TestCase TestCase `gorm:"foreignKey:TestCaseID;references:ID;constraint:OnDelete:CASCADE;"`
}

func (ex *Execution) BeforeCreate(_ *gorm.DB) error {
	if ex.ID == uuid.Nil {
		ex.ID = uuid.New()
	}
	if ex.RanAt.IsZero() {
		ex.RanAt = time.Now().UTC()
	}
	return nil
}

type CoverageReport struct {
	ID           uuid.UUID      `gorm:"type:uuid;primaryKey"`
	SchemaID     uuid.UUID      `gorm:"type:uuid;not null;uniqueIndex"`
	EndpointPct  float64        `gorm:"type:numeric(5,2);not null"`
	CategoryJSON datatypes.JSON `gorm:"type:jsonb;not null"`
	GeneratedAt  time.Time      `gorm:"not null"`

	Schema Schema `gorm:"foreignKey:SchemaID;references:ID;constraint:OnDelete:CASCADE;"`
}

func (cr *CoverageReport) BeforeCreate(_ *gorm.DB) error {
	if cr.ID == uuid.Nil {
		cr.ID = uuid.New()
	}
	if cr.GeneratedAt.IsZero() {
		cr.GeneratedAt = time.Now().UTC()
	}
	return nil
}
