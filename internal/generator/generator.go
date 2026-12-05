// Package generator derives deterministic API test cases from an endpoint's
// OpenAPI contract.
//
// Every test case comes from a named rule (see rules.go) and carries:
//   - a stable rule ID (e.g. NEG-MISSING-FIELD) and human-readable name,
//   - a stable case key (same endpoint + rule + variant → same key),
//   - an Expectation derived from the documented responses.
//
// Generation is deterministic: the same endpoint always yields byte-identical
// payloads and expectations, which makes runs comparable over time.
package generator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/models"
)

// Version identifies the generation algorithm. Bump it whenever generated
// cases change, so stored test cases from older versions are regenerated
// instead of reused on re-upload.
const Version = 2

// Generator produces test cases for an endpoint.
type Generator struct{}

// NewGenerator creates a new Generator.
func NewGenerator() *Generator {
	return &Generator{}
}

// Version reports the generation algorithm version.
func (g *Generator) Version() int { return Version }

// endpointSpec is the decoded contract of one endpoint.
type endpointSpec struct {
	method       string
	path         string
	params       []*openapi3.Parameter // sorted by location, then name
	bodyMime     string
	body         *openapi3.Schema // nil when the endpoint takes no body
	bodyExample  any
	responses    responseSpec
	rawResponses json.RawMessage
	authRequired bool
}

func decodeEndpoint(ep models.Endpoint) (*endpointSpec, error) {
	spec := &endpointSpec{
		method:       strings.ToUpper(ep.Method),
		path:         ep.Path,
		authRequired: ep.AuthRequired,
		responses:    parseResponses(json.RawMessage(ep.ResponseSchemaJSON)),
		rawResponses: json.RawMessage(ep.ResponseSchemaJSON),
	}

	if len(ep.ParametersJSON) > 0 {
		var refs []*openapi3.ParameterRef
		if err := json.Unmarshal(ep.ParametersJSON, &refs); err != nil {
			return nil, fmt.Errorf("unmarshal parameters: %w", err)
		}
		for _, ref := range refs {
			if ref == nil || ref.Value == nil || ref.Value.Name == "" {
				continue
			}
			switch ref.Value.In {
			case "path", "query", "header":
				spec.params = append(spec.params, ref.Value)
			}
		}
		sort.SliceStable(spec.params, func(i, j int) bool {
			if spec.params[i].In != spec.params[j].In {
				return locationOrder(spec.params[i].In) < locationOrder(spec.params[j].In)
			}
			return spec.params[i].Name < spec.params[j].Name
		})
	}

	if len(ep.RequestSchemaJSON) > 0 {
		var content openapi3.Content
		if err := json.Unmarshal(ep.RequestSchemaJSON, &content); err != nil {
			return nil, fmt.Errorf("unmarshal request schema: %w", err)
		}
		mime, mt := pickRequestMediaType(content)
		if mt != nil && mt.Schema != nil && mt.Schema.Value != nil {
			spec.bodyMime = mime
			spec.body = mt.Schema.Value
			spec.bodyExample = mt.Example
		}
	}
	return spec, nil
}

func locationOrder(in string) int {
	switch in {
	case "path":
		return 0
	case "query":
		return 1
	default:
		return 2
	}
}

// pickRequestMediaType prefers JSON, then form encoding, deterministically.
func pickRequestMediaType(content openapi3.Content) (string, *openapi3.MediaType) {
	if mt := jsonMediaType(content); mt != nil {
		return "application/json", mt
	}
	if mt := content["application/x-www-form-urlencoded"]; mt != nil {
		return "application/x-www-form-urlencoded", mt
	}
	return "", nil
}

// Generate returns the test cases for one endpoint.
func (g *Generator) Generate(_ context.Context, endpoint models.Endpoint) ([]models.TestCase, error) {
	spec, err := decodeEndpoint(endpoint)
	if err != nil {
		return nil, err
	}

	var cases []models.TestCase
	for _, rule := range rules {
		for _, c := range rule.apply(spec) {
			tc, err := buildTestCase(endpoint.ID, spec, rule, c)
			if err != nil {
				return nil, err
			}
			cases = append(cases, tc)
		}
	}
	return cases, nil
}

func buildTestCase(endpointID uuid.UUID, spec *endpointSpec, rule rule, c caseSpec) (models.TestCase, error) {
	c.payload.Description = c.name
	payloadJSON, err := json.Marshal(c.payload)
	if err != nil {
		return models.TestCase{}, fmt.Errorf("marshal payload for %s: %w", rule.ID, err)
	}
	expectationJSON, err := json.Marshal(c.expect)
	if err != nil {
		return models.TestCase{}, fmt.Errorf("marshal expectation for %s: %w", rule.ID, err)
	}
	return models.TestCase{
		EndpointID:      endpointID,
		Category:        rule.Category,
		RuleID:          rule.ID,
		Name:            c.name,
		CaseKey:         CaseKey(spec.method, spec.path, rule.ID, c.variant),
		PayloadJSON:     payloadJSON,
		ExpectationJSON: expectationJSON,
		ExpectedStatus:  c.expect.PrimaryStatus(),
	}, nil
}

// CaseKey is a stable identifier for a generated case: the same endpoint,
// rule and variant always map to the same key across uploads.
func CaseKey(method, path, ruleID, variant string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(method) + " " + path + "|" + ruleID + "|" + variant))
	return hex.EncodeToString(sum[:])[:24]
}

// RuleInfo describes a generation rule for documentation and UIs.
type RuleInfo struct {
	ID          string                  `json:"id"`
	Title       string                  `json:"title"`
	Category    models.TestCaseCategory `json:"category"`
	Description string                  `json:"description"`
}

// Rules lists every generation rule in execution order.
func Rules() []RuleInfo {
	out := make([]RuleInfo, 0, len(rules))
	for _, r := range rules {
		out = append(out, RuleInfo{ID: r.ID, Title: r.Title, Category: r.Category, Description: r.Description})
	}
	return out
}
