package generator

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Expectation describes which responses a test case accepts. It replaces the
// single hard-coded expected status of generator v1: real APIs legitimately
// answer a valid POST with 201 or 204, and reject invalid input with 400 or
// 422. A response passes when its status matches AND every enabled check passes.
type Expectation struct {
	// StatusCodes are accepted exact codes.
	StatusCodes []int `json:"status_codes,omitempty"`
	// StatusClasses are accepted classes: 2 means any 2xx, 4 any 4xx.
	StatusClasses []int `json:"status_classes,omitempty"`
	// BelowStatus accepts any status lower than this value; 500 means
	// "the server must not fail", used by injection probes.
	BelowStatus int `json:"below_status,omitempty"`
	// ValidateBody validates the response body against the schema documented
	// for the returned status code.
	ValidateBody bool `json:"validate_body,omitempty"`
	// NotReflected fails the test if this exact string appears unescaped in an
	// HTML response (reflected XSS).
	NotReflected string `json:"not_reflected,omitempty"`
}

// LegacyExpectation reproduces generator v1 semantics (exact status match)
// for test cases stored before expectations existed.
func LegacyExpectation(status int) Expectation {
	return Expectation{StatusCodes: []int{status}}
}

// MatchStatus reports whether code is accepted.
func (e Expectation) MatchStatus(code int) bool {
	for _, c := range e.StatusCodes {
		if c == code {
			return true
		}
	}
	for _, class := range e.StatusClasses {
		if code/100 == class {
			return true
		}
	}
	return e.BelowStatus > 0 && code > 0 && code < e.BelowStatus
}

// Describe renders the accepted statuses for humans, e.g. "201", "2xx",
// "401 | 403", "< 500".
func (e Expectation) Describe() string {
	var parts []string
	for _, c := range e.StatusCodes {
		parts = append(parts, strconv.Itoa(c))
	}
	for _, class := range e.StatusClasses {
		parts = append(parts, fmt.Sprintf("%dxx", class))
	}
	if e.BelowStatus > 0 {
		parts = append(parts, fmt.Sprintf("< %d", e.BelowStatus))
	}
	if len(parts) == 0 {
		return "any"
	}
	return strings.Join(parts, " | ")
}

// PrimaryStatus is a single representative status for legacy displays.
func (e Expectation) PrimaryStatus() int {
	switch {
	case len(e.StatusCodes) > 0:
		return e.StatusCodes[0]
	case len(e.StatusClasses) > 0:
		return e.StatusClasses[0] * 100
	case e.BelowStatus > 0:
		return e.BelowStatus - 1
	}
	return 0
}

// ParseExpectation decodes stored expectation JSON, falling back to the legacy
// exact-status expectation when none is stored.
func ParseExpectation(raw []byte, legacyStatus int) Expectation {
	if len(raw) > 0 && string(raw) != "null" {
		var e Expectation
		if err := json.Unmarshal(raw, &e); err == nil {
			return e
		}
	}
	return LegacyExpectation(legacyStatus)
}

// responseSpec is the documented responses of an endpoint.
type responseSpec struct {
	codes   []int // exact documented codes, sorted
	classes []int // documented "2XX"-style ranges
	hasDef  bool  // documents a "default" response
}

func parseResponses(raw json.RawMessage) responseSpec {
	var spec responseSpec
	var m map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil {
		return spec
	}
	for key := range m {
		k := strings.ToUpper(strings.TrimSpace(key))
		switch {
		case k == "DEFAULT":
			spec.hasDef = true
		case len(k) == 3 && k[1:] == "XX" && k[0] >= '1' && k[0] <= '5':
			spec.classes = append(spec.classes, int(k[0]-'0'))
		default:
			if code, err := strconv.Atoi(k); err == nil && code >= 100 && code <= 599 {
				spec.codes = append(spec.codes, code)
			}
		}
	}
	sort.Ints(spec.codes)
	sort.Ints(spec.classes)
	return spec
}

// success is the expectation for a valid request: the documented 2xx codes
// (and 2XX ranges); any 2xx if the spec documents none.
func (r responseSpec) success() Expectation {
	e := Expectation{ValidateBody: true}
	for _, c := range r.codes {
		if c/100 == 2 {
			e.StatusCodes = append(e.StatusCodes, c)
		}
	}
	for _, class := range r.classes {
		if class == 2 {
			e.StatusClasses = append(e.StatusClasses, 2)
		}
	}
	if len(e.StatusCodes) == 0 && len(e.StatusClasses) == 0 {
		e.StatusClasses = []int{2}
	}
	return e
}

// clientError is the expectation for invalid input: the API must reject it
// with any 4xx — never accept it (2xx) and never crash (5xx). The response
// body is still validated against the documented error schema, if any.
func (r responseSpec) clientError() Expectation {
	return Expectation{StatusClasses: []int{4}, ValidateBody: true}
}

// DocumentedSchema returns the JSON schema documented for a response status
// (raw is an endpoint's stored responses JSON): exact code first, then its
// "NXX" range, then "default". ok is false when that response has no JSON
// body schema, i.e. there is nothing to validate against.
func DocumentedSchema(raw json.RawMessage, status int) (schema *openapi3.Schema, ok bool) {
	var responses map[string]*openapi3.Response
	if len(raw) == 0 || json.Unmarshal(raw, &responses) != nil {
		return nil, false
	}
	upper := map[string]*openapi3.Response{}
	for k, v := range responses {
		upper[strings.ToUpper(k)] = v
	}
	for _, key := range []string{strconv.Itoa(status), fmt.Sprintf("%dXX", status/100), "DEFAULT"} {
		resp := upper[key]
		if resp == nil {
			continue
		}
		mt := jsonMediaType(resp.Content)
		if mt == nil || mt.Schema == nil || mt.Schema.Value == nil {
			return nil, false
		}
		return mt.Schema.Value, true
	}
	return nil, false
}

// jsonMediaType picks the JSON media type from content deterministically:
// application/json first, then any +json type, in sorted order.
func jsonMediaType(content openapi3.Content) *openapi3.MediaType {
	if mt := content["application/json"]; mt != nil {
		return mt
	}
	keys := make([]string, 0, len(content))
	for k := range content {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		base := strings.ToLower(strings.TrimSpace(strings.SplitN(k, ";", 2)[0]))
		if strings.HasSuffix(base, "+json") || base == "application/json" {
			return content[k]
		}
	}
	return nil
}
