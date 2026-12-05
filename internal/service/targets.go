package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/domainverify"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/repository"
)

// DomainVerifier checks a proof of ownership for host.
type DomainVerifier interface {
	Verify(ctx context.Context, host, token string) error
}

// TargetItem is the API representation of a target host and how to verify it.
type TargetItem struct {
	ID             uuid.UUID `json:"id"`
	Host           string    `json:"host"`
	Verified       bool      `json:"verified"`
	VerifiedAt     *string   `json:"verified_at"`
	DNSRecordName  string    `json:"dns_record_name"`
	DNSRecordValue string    `json:"dns_record_value"`
	HTTPURL        string    `json:"http_url"`
	HTTPBody       string    `json:"http_body"`
}

// TargetService manages per-project target hosts and their ownership proofs.
type TargetService struct {
	targets  repository.TargetRepository
	access   Access
	verifier DomainVerifier
	limits   Limits
}

func NewTargetService(targets repository.TargetRepository, projects repository.ProjectRepository, verifier DomainVerifier, limits Limits) *TargetService {
	return &TargetService{targets: targets, access: NewAccess(projects), verifier: verifier, limits: limits}
}

var hostnameRE = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// NormalizeHost extracts and validates the hostname from a URL or bare host.
// Only DNS names can be verified; ports are ignored (ownership is per host).
func NormalizeHost(input string) (string, error) {
	input = strings.TrimSpace(strings.ToLower(input))
	if input == "" {
		return "", errors.New("host is required")
	}
	if !strings.Contains(input, "://") {
		input = "https://" + input
	}
	u, err := url.Parse(input)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("%q is not a valid host or URL", input)
	}
	host := strings.TrimSuffix(u.Hostname(), ".")
	if _, err := netip.ParseAddr(host); err == nil {
		return "", errors.New("IP addresses cannot be verified; use a DNS hostname")
	}
	if len(host) > 253 || !hostnameRE.MatchString(host) {
		return "", fmt.Errorf("%q is not a valid public hostname", host)
	}
	return host, nil
}

// AddTarget registers host for verification (idempotent per project+host).
func (s *TargetService) AddTarget(ctx context.Context, userID, projectID uuid.UUID, hostOrURL string) (TargetItem, error) {
	if err := s.access.Project(ctx, userID, projectID); err != nil {
		return TargetItem{}, err
	}
	host, err := NormalizeHost(hostOrURL)
	if err != nil {
		return TargetItem{}, Invalid("%s", err.Error())
	}

	existing, err := s.targets.FindTarget(ctx, projectID, host)
	if err != nil {
		return TargetItem{}, err
	}
	if existing != nil {
		return toTargetItem(*existing), nil
	}

	count, err := s.targets.CountTargets(ctx, projectID)
	if err != nil {
		return TargetItem{}, err
	}
	if int(count) >= s.limits.MaxTargetsPerProject {
		return TargetItem{}, QuotaExceeded("target_limit", fmt.Sprintf("target limit reached (%d) for this project", s.limits.MaxTargetsPerProject))
	}

	token, err := randomToken()
	if err != nil {
		return TargetItem{}, err
	}
	target := &models.TargetDomain{ProjectID: projectID, Host: host, Token: token}
	if err := s.targets.CreateTarget(ctx, target); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			existing, findErr := s.targets.FindTarget(ctx, projectID, host)
			if findErr == nil && existing != nil {
				return toTargetItem(*existing), nil
			}
		}
		return TargetItem{}, err
	}
	return toTargetItem(*target), nil
}

func (s *TargetService) ListTargets(ctx context.Context, userID, projectID uuid.UUID) ([]TargetItem, error) {
	if err := s.access.Project(ctx, userID, projectID); err != nil {
		return nil, err
	}
	targets, err := s.targets.ListTargets(ctx, projectID)
	if err != nil {
		return nil, err
	}
	items := make([]TargetItem, 0, len(targets))
	for _, t := range targets {
		items = append(items, toTargetItem(t))
	}
	return items, nil
}

// VerifyTarget checks the ownership proof and marks the target verified.
func (s *TargetService) VerifyTarget(ctx context.Context, userID, projectID, targetID uuid.UUID) (TargetItem, error) {
	if err := s.access.Project(ctx, userID, projectID); err != nil {
		return TargetItem{}, err
	}
	target, err := s.targets.FindTargetByID(ctx, projectID, targetID)
	if err != nil {
		return TargetItem{}, err
	}
	if target == nil {
		return TargetItem{}, NotFound("target")
	}
	if target.VerifiedAt != nil {
		return toTargetItem(*target), nil
	}
	if err := s.verifier.Verify(ctx, target.Host, target.Token); err != nil {
		return TargetItem{}, &Error{Kind: KindInvalid, Code: "verification_failed", Message: "verification failed: " + err.Error()}
	}
	now := time.Now().UTC()
	if err := s.targets.MarkTargetVerified(ctx, target.ID, now); err != nil {
		return TargetItem{}, err
	}
	target.VerifiedAt = &now
	return toTargetItem(*target), nil
}

// IsHostVerified reports whether host is a verified target of projectID.
func (s *TargetService) IsHostVerified(ctx context.Context, projectID uuid.UUID, host string) (bool, error) {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	target, err := s.targets.FindTarget(ctx, projectID, host)
	if err != nil {
		return false, err
	}
	return target != nil && target.VerifiedAt != nil, nil
}

func toTargetItem(t models.TargetDomain) TargetItem {
	item := TargetItem{
		ID:             t.ID,
		Host:           t.Host,
		Verified:       t.VerifiedAt != nil,
		DNSRecordName:  domainverify.RecordName(t.Host),
		DNSRecordValue: domainverify.RecordValue(t.Token),
		HTTPURL:        domainverify.WellKnownURL(t.Host),
		HTTPBody:       t.Token,
	}
	if t.VerifiedAt != nil {
		s := formatTime(*t.VerifiedAt)
		item.VerifiedAt = &s
	}
	return item
}

func randomToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
