package generator

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/UjjwalVandur/TestBud/internal/models"
)

const (
	maxBoundaryCasesPerEndpoint = 24
	maxVariantCasesPerRule      = 15
	oversizedProbeBytes         = 5 << 20
	rateLimitProbeRequests      = 30

	sqlInjectionPayload = "' OR '1'='1' --"
	xssPayload          = `<script>alert("testbud")</script>`
	malformedJSON       = `{"testbud": "malformed",`
)

// authLikePath matches endpoints where missing rate limiting enables brute force.
var authLikePath = regexp.MustCompile(`(?i)(login|signin|sign-in|token|auth|password|otp|verify)`)

// rule is one generation strategy. apply must be deterministic.
type rule struct {
	ID          string
	Title       string
	Category    models.TestCaseCategory
	Description string
	apply       func(*endpointSpec) []caseSpec
}

// caseSpec is one generated case before persistence.
type caseSpec struct {
	variant string // distinguishes cases of the same rule (e.g. field name)
	name    string
	payload TestCasePayload
	expect  Expectation
}

var rules = []rule{
	{"POS-VALID", "Valid request", models.CategoryPositive,
		"All parameters and body fields set to valid values; expects a documented 2xx response matching its schema.", rulePositiveValid},
	{"POS-REQUIRED-ONLY", "Only required inputs", models.CategoryPositive,
		"Only required parameters and body fields; optional inputs must really be optional.", rulePositiveRequiredOnly},
	{"NEG-MISSING-PARAM", "Missing required parameter", models.CategoryNegative,
		"Omits one required query/header parameter; expects a 4xx.", ruleMissingParam},
	{"NEG-MISSING-FIELD", "Missing required body field", models.CategoryNegative,
		"Omits one required body field; expects a 4xx.", ruleMissingField},
	{"NEG-WRONG-TYPE-PARAM", "Wrongly typed parameter", models.CategoryNegative,
		"Sends a non-numeric/non-boolean value for a typed parameter; expects a 4xx.", ruleWrongTypeParam},
	{"NEG-WRONG-TYPE-FIELD", "Wrongly typed body field", models.CategoryNegative,
		"Sends a value of the wrong JSON type for one body field; expects a 4xx.", ruleWrongTypeField},
	{"NEG-INVALID-ENUM", "Value outside enum", models.CategoryNegative,
		"Sends a value not in the documented enum; expects a 4xx.", ruleInvalidEnum},
	{"NEG-MALFORMED-JSON", "Malformed JSON body", models.CategoryNegative,
		"Sends syntactically invalid JSON; expects a 4xx, never a 5xx.", ruleMalformedJSON},
	{"NEG-WRONG-BODY-TYPE", "Body of the wrong type", models.CategoryNegative,
		"Sends a JSON value of the wrong top-level type (e.g. array instead of object); expects a 4xx.", ruleWrongBodyType},
	{"BND-RANGE", "Numeric boundaries", models.CategoryBoundary,
		"Values at and just outside minimum/maximum (incl. exclusive bounds).", ruleBoundaryRange},
	{"BND-LENGTH", "String length boundaries", models.CategoryBoundary,
		"Strings at and just outside minLength/maxLength.", ruleBoundaryLength},
	{"BND-ITEMS", "Array size boundaries", models.CategoryBoundary,
		"Arrays just outside minItems/maxItems.", ruleBoundaryItems},
	{"SEC-NO-AUTH", "Missing credentials", models.CategorySecurity,
		"Protected endpoint called without credentials; expects 401 or 403.", ruleNoAuth},
	{"SEC-OTHER-USER", "Another user's credentials", models.CategorySecurity,
		"Resource endpoint called with a second user's credentials (run alt_auth_headers); expects 403 or 404.", ruleOtherUser},
	{"SEC-SQL-INJECTION", "SQL injection probe", models.CategorySecurity,
		"Injects a SQL payload into every string input; the API must not fail with a 5xx.", ruleSQLInjection},
	{"SEC-XSS", "Reflected XSS probe", models.CategorySecurity,
		"Injects a script payload into every string input; must not 5xx or reflect it unescaped in HTML.", ruleXSS},
	{"SEC-OVERSIZED-BODY", "Oversized body", models.CategorySecurity,
		"Sends a 5 MB body; expects a 4xx (e.g. 413), not acceptance or a crash.", ruleOversized},
	{"SEC-RATE-LIMIT", "Brute-force rate limiting", models.CategorySecurity,
		"Sends repeated requests to an authentication-like endpoint; expects a 429.", ruleRateLimit},
}

// ---------- request building ----------

// requestOptions controls how a base request is built.
type requestOptions struct {
	requiredOnly bool
	skipParam    string // "in:name" omitted
	skipField    string // top-level body field omitted
}

func (s *endpointSpec) values(ruleID, variant string) valueGen {
	return valueGen{seed: s.method + " " + s.path + "|" + ruleID + "|" + variant}
}

// request builds a valid request, optionally reduced per opts.
func (s *endpointSpec) request(g valueGen, opts requestOptions) TestCasePayload {
	p := TestCasePayload{UseVariables: true}
	for _, param := range s.params {
		key := param.In + ":" + param.Name
		if key == opts.skipParam || (opts.requiredOnly && !param.Required && param.In != "path") {
			continue
		}
		v := paramValue(g, param)
		setParam(&p, param.In, param.Name, stringify(v))
	}
	if s.body != nil {
		p.ContentType = s.bodyMime
		p.Body = s.bodyValue(g, opts)
	}
	return p
}

func paramValue(g valueGen, param *openapi3.Parameter) any {
	if param.Example != nil {
		return param.Example
	}
	if param.Schema != nil && param.Schema.Value != nil {
		return g.valid(param.Schema.Value, param.In+"."+param.Name)
	}
	return "sample"
}

func (s *endpointSpec) bodyValue(g valueGen, opts requestOptions) any {
	obj := objectSchema(s.body)
	if primaryType(obj) != "object" {
		if s.bodyExample != nil && !opts.requiredOnly {
			return s.bodyExample
		}
		return g.valid(s.body, "body")
	}
	// Build the object field by field so fields can be dropped individually.
	var example map[string]any
	if ex, ok := s.bodyExample.(map[string]any); ok {
		example = ex
	}
	out := map[string]any{}
	for _, name := range sortedPropertyNames(obj) {
		prop := obj.Properties[name].Value
		if prop == nil || prop.ReadOnly || name == opts.skipField {
			continue
		}
		if opts.requiredOnly && !isRequired(obj, name) {
			continue
		}
		if v, ok := example[name]; ok {
			out[name] = v
			continue
		}
		out[name] = g.valid(prop, "body."+name)
	}
	return out
}

func setParam(p *TestCasePayload, in, name, value string) {
	switch in {
	case "path":
		if p.PathParams == nil {
			p.PathParams = map[string]string{}
		}
		p.PathParams[name] = value
	case "query":
		if p.QueryParams == nil {
			p.QueryParams = map[string]string{}
		}
		p.QueryParams[name] = value
	case "header":
		if p.Headers == nil {
			p.Headers = map[string]string{}
		}
		p.Headers[name] = value
	}
}

func (s *endpointSpec) hasPathParams() bool {
	for _, p := range s.params {
		if p.In == "path" {
			return true
		}
	}
	return false
}

func (s *endpointSpec) pathParamNames() []string {
	var names []string
	for _, p := range s.params {
		if p.In == "path" {
			names = append(names, p.Name)
		}
	}
	return names
}

// bodyObject returns the (allOf-merged) body schema when the body is an object.
func (s *endpointSpec) bodyObject() *openapi3.Schema {
	if s.body == nil {
		return nil
	}
	obj := objectSchema(s.body)
	if primaryType(obj) != "object" {
		return nil
	}
	return obj
}

// success is the positive expectation. For endpoints addressing a specific
// resource, a documented 404 is also acceptable: generated IDs may not exist
// unless the project defines variables with real IDs.
func (s *endpointSpec) success() Expectation {
	e := s.responses.success()
	if s.hasPathParams() {
		for _, c := range s.responses.codes {
			if c == 404 {
				e.StatusCodes = append(e.StatusCodes, 404)
			}
		}
	}
	return e
}

func capCases(cases []caseSpec, max int) []caseSpec {
	if len(cases) > max {
		return cases[:max]
	}
	return cases
}

func quote(name string) string { return "`" + name + "`" }

// ---------- positive ----------

func rulePositiveValid(s *endpointSpec) []caseSpec {
	return []caseSpec{{
		name:    "Valid request",
		payload: s.request(s.values("POS-VALID", ""), requestOptions{}),
		expect:  s.success(),
	}}
}

func rulePositiveRequiredOnly(s *endpointSpec) []caseSpec {
	optional := false
	for _, p := range s.params {
		if !p.Required && p.In != "path" {
			optional = true
		}
	}
	if obj := s.bodyObject(); obj != nil {
		for _, name := range sortedPropertyNames(obj) {
			if prop := obj.Properties[name].Value; prop != nil && !prop.ReadOnly && !isRequired(obj, name) {
				optional = true
			}
		}
	}
	if !optional {
		return nil
	}
	return []caseSpec{{
		name:    "Valid request with only required inputs",
		payload: s.request(s.values("POS-REQUIRED-ONLY", ""), requestOptions{requiredOnly: true}),
		expect:  s.success(),
	}}
}

// ---------- negative ----------

func ruleMissingParam(s *endpointSpec) []caseSpec {
	var out []caseSpec
	for _, param := range s.params {
		// A missing path parameter cannot be expressed in a URL.
		if !param.Required || param.In == "path" {
			continue
		}
		key := param.In + ":" + param.Name
		out = append(out, caseSpec{
			variant: key,
			name:    fmt.Sprintf("Missing required %s parameter %s", param.In, quote(param.Name)),
			payload: s.request(s.values("NEG-MISSING-PARAM", key), requestOptions{skipParam: key}),
			expect:  s.responses.clientError(),
		})
	}
	return capCases(out, maxVariantCasesPerRule)
}

func ruleMissingField(s *endpointSpec) []caseSpec {
	obj := s.bodyObject()
	if obj == nil {
		return nil
	}
	var out []caseSpec
	for _, name := range sortedPropertyNames(obj) {
		prop := obj.Properties[name].Value
		if prop == nil || prop.ReadOnly || !isRequired(obj, name) {
			continue
		}
		out = append(out, caseSpec{
			variant: name,
			name:    fmt.Sprintf("Missing required body field %s", quote(name)),
			payload: s.request(s.values("NEG-MISSING-FIELD", name), requestOptions{skipField: name}),
			expect:  s.responses.clientError(),
		})
	}
	return capCases(out, maxVariantCasesPerRule)
}

func ruleWrongTypeParam(s *endpointSpec) []caseSpec {
	var out []caseSpec
	for _, param := range s.params {
		if param.Schema == nil || param.Schema.Value == nil {
			continue
		}
		switch primaryType(param.Schema.Value) {
		case "integer", "number", "boolean":
		default:
			continue // every URL value is text, so only typed params can be "wrong"
		}
		bad, _ := wrongType(param.Schema.Value)
		key := param.In + ":" + param.Name
		p := s.request(s.values("NEG-WRONG-TYPE-PARAM", key), requestOptions{})
		setParam(&p, param.In, param.Name, stringify(bad))
		p.PinnedParams = []string{param.Name}
		out = append(out, caseSpec{
			variant: key,
			name:    fmt.Sprintf("Non-%s value for %s parameter %s", primaryType(param.Schema.Value), param.In, quote(param.Name)),
			payload: p,
			expect:  s.responses.clientError(),
		})
	}
	return capCases(out, maxVariantCasesPerRule)
}

func ruleWrongTypeField(s *endpointSpec) []caseSpec {
	obj := s.bodyObject()
	if obj == nil || s.bodyMime != "application/json" {
		return nil
	}
	var out []caseSpec
	for _, name := range sortedPropertyNames(obj) {
		prop := obj.Properties[name].Value
		if prop == nil || prop.ReadOnly || prop.Nullable {
			continue
		}
		bad, ok := wrongType(prop)
		if !ok {
			continue
		}
		p := s.request(s.values("NEG-WRONG-TYPE-FIELD", name), requestOptions{})
		if body, isMap := p.Body.(map[string]any); isMap {
			body[name] = bad
		}
		out = append(out, caseSpec{
			variant: name,
			name:    fmt.Sprintf("Wrong JSON type for body field %s (expected %s)", quote(name), primaryType(prop)),
			payload: p,
			expect:  s.responses.clientError(),
		})
	}
	return capCases(out, maxVariantCasesPerRule)
}

func ruleInvalidEnum(s *endpointSpec) []caseSpec {
	const invalid = "testbud-invalid-enum-value"
	var out []caseSpec
	for _, param := range s.params {
		if param.Schema == nil || param.Schema.Value == nil || len(param.Schema.Value.Enum) == 0 {
			continue
		}
		key := param.In + ":" + param.Name
		p := s.request(s.values("NEG-INVALID-ENUM", key), requestOptions{})
		setParam(&p, param.In, param.Name, invalid)
		p.PinnedParams = []string{param.Name}
		out = append(out, caseSpec{
			variant: key,
			name:    fmt.Sprintf("Value outside enum for %s parameter %s", param.In, quote(param.Name)),
			payload: p,
			expect:  s.responses.clientError(),
		})
	}
	if obj := s.bodyObject(); obj != nil {
		for _, name := range sortedPropertyNames(obj) {
			prop := obj.Properties[name].Value
			if prop == nil || prop.ReadOnly || len(prop.Enum) == 0 {
				continue
			}
			p := s.request(s.values("NEG-INVALID-ENUM", "body."+name), requestOptions{})
			if body, ok := p.Body.(map[string]any); ok {
				body[name] = invalid
			}
			out = append(out, caseSpec{
				variant: "body." + name,
				name:    fmt.Sprintf("Value outside enum for body field %s", quote(name)),
				payload: p,
				expect:  s.responses.clientError(),
			})
		}
	}
	return capCases(out, maxVariantCasesPerRule)
}

func ruleMalformedJSON(s *endpointSpec) []caseSpec {
	if s.body == nil || s.bodyMime != "application/json" {
		return nil
	}
	p := s.request(s.values("NEG-MALFORMED-JSON", ""), requestOptions{})
	p.Body = nil
	raw := malformedJSON
	p.RawBody = &raw
	return []caseSpec{{name: "Malformed JSON body", payload: p, expect: s.responses.clientError()}}
}

func ruleWrongBodyType(s *endpointSpec) []caseSpec {
	if s.body == nil || s.bodyMime != "application/json" {
		return nil
	}
	var bad any
	switch primaryType(objectSchema(s.body)) {
	case "object":
		bad = []any{"testbud"}
	case "array":
		bad = map[string]any{"testbud": true}
	default:
		return nil
	}
	p := s.request(s.values("NEG-WRONG-BODY-TYPE", ""), requestOptions{})
	p.Body = bad
	return []caseSpec{{name: "Request body of the wrong JSON type", payload: p, expect: s.responses.clientError()}}
}

// ---------- boundaries ----------

// boundaryTarget is one constrained input: a parameter or top-level body field.
type boundaryTarget struct {
	in     string // path, query, header, body
	name   string
	schema *openapi3.Schema
}

func (t boundaryTarget) key() string { return t.in + ":" + t.name }

func (t boundaryTarget) label() string {
	if t.in == "body" {
		return "body field " + quote(t.name)
	}
	return t.in + " parameter " + quote(t.name)
}

func (s *endpointSpec) boundaryTargets() []boundaryTarget {
	var out []boundaryTarget
	for _, p := range s.params {
		if p.Schema != nil && p.Schema.Value != nil {
			out = append(out, boundaryTarget{in: p.In, name: p.Name, schema: p.Schema.Value})
		}
	}
	if obj := s.bodyObject(); obj != nil {
		for _, name := range sortedPropertyNames(obj) {
			if prop := obj.Properties[name].Value; prop != nil && !prop.ReadOnly {
				out = append(out, boundaryTarget{in: "body", name: name, schema: prop})
			}
		}
	}
	return out
}

// boundaryCase builds a request where only target carries value.
func (s *endpointSpec) boundaryCase(ruleID string, t boundaryTarget, kind, desc string, value any, valid bool) caseSpec {
	variant := t.key() + ":" + kind
	p := s.request(s.values(ruleID, variant), requestOptions{})
	if t.in == "body" {
		if body, ok := p.Body.(map[string]any); ok {
			body[t.name] = value
		}
	} else {
		setParam(&p, t.in, t.name, stringify(value))
		p.PinnedParams = []string{t.name}
	}
	expect := s.responses.clientError()
	if valid {
		expect = s.responses.success()
		if t.in == "path" {
			// A valid but arbitrary ID may legitimately not exist.
			expect.StatusCodes = append(expect.StatusCodes, 404)
		}
	}
	return caseSpec{
		variant: variant,
		name:    fmt.Sprintf("%s %s", strings.ToUpper(t.label()[:1])+t.label()[1:], desc),
		payload: p,
		expect:  expect,
	}
}

func ruleBoundaryRange(s *endpointSpec) []caseSpec {
	var out []caseSpec
	for _, t := range s.boundaryTargets() {
		typ := primaryType(t.schema)
		if typ != "integer" && typ != "number" {
			continue
		}
		integer := typ == "integer"
		step := 1.0
		if !integer {
			step = 0.01
		}
		lo, hi := numericBounds(t.schema, integer)
		num := func(v float64) any {
			if integer {
				return int64(v)
			}
			return v
		}
		if lo != nil {
			out = append(out,
				s.boundaryCase("BND-RANGE", t, "min", fmt.Sprintf("at minimum (%v)", num(*lo)), num(*lo), true),
				s.boundaryCase("BND-RANGE", t, "below-min", fmt.Sprintf("below minimum (%v)", num(*lo-step)), num(*lo-step), false))
		}
		if hi != nil {
			out = append(out,
				s.boundaryCase("BND-RANGE", t, "max", fmt.Sprintf("at maximum (%v)", num(*hi)), num(*hi), true),
				s.boundaryCase("BND-RANGE", t, "above-max", fmt.Sprintf("above maximum (%v)", num(*hi+step)), num(*hi+step), false))
		}
	}
	return capCases(out, maxBoundaryCasesPerEndpoint)
}

func ruleBoundaryLength(s *endpointSpec) []caseSpec {
	var out []caseSpec
	for _, t := range s.boundaryTargets() {
		if primaryType(t.schema) != "string" || len(t.schema.Enum) > 0 {
			continue
		}
		if minLen := t.schema.MinLength; minLen > 0 {
			out = append(out,
				s.boundaryCase("BND-LENGTH", t, "min-length", fmt.Sprintf("at minLength (%d)", minLen), strings.Repeat("a", int(minLen)), true),
				s.boundaryCase("BND-LENGTH", t, "below-min-length", fmt.Sprintf("below minLength (%d)", minLen-1), strings.Repeat("a", int(minLen)-1), false))
		}
		if maxLen := t.schema.MaxLength; maxLen != nil && *maxLen < 100000 {
			out = append(out,
				s.boundaryCase("BND-LENGTH", t, "max-length", fmt.Sprintf("at maxLength (%d)", *maxLen), strings.Repeat("a", int(*maxLen)), true),
				s.boundaryCase("BND-LENGTH", t, "above-max-length", fmt.Sprintf("above maxLength (%d)", *maxLen+1), strings.Repeat("a", int(*maxLen)+1), false))
		}
	}
	return capCases(out, maxBoundaryCasesPerEndpoint)
}

func ruleBoundaryItems(s *endpointSpec) []caseSpec {
	var out []caseSpec
	for _, t := range s.boundaryTargets() {
		if t.in != "body" || primaryType(t.schema) != "array" {
			continue
		}
		g := s.values("BND-ITEMS", t.key())
		item := func() any {
			if t.schema.Items != nil {
				return g.valid(t.schema.Items.Value, "body."+t.name+"[]")
			}
			return "sample"
		}
		list := func(n int) []any {
			out := make([]any, 0, n)
			for i := 0; i < n; i++ {
				out = append(out, item())
			}
			return out
		}
		if minItems := t.schema.MinItems; minItems > 0 {
			out = append(out, s.boundaryCase("BND-ITEMS", t, "below-min-items", fmt.Sprintf("with fewer than minItems (%d)", minItems-1), list(int(minItems)-1), false))
		}
		if maxItems := t.schema.MaxItems; maxItems != nil && *maxItems < 1000 {
			out = append(out, s.boundaryCase("BND-ITEMS", t, "above-max-items", fmt.Sprintf("with more than maxItems (%d)", *maxItems+1), list(int(*maxItems)+1), false))
		}
	}
	return capCases(out, maxBoundaryCasesPerEndpoint)
}

// ---------- security ----------

func ruleNoAuth(s *endpointSpec) []caseSpec {
	if !s.authRequired {
		return nil
	}
	p := s.request(s.values("SEC-NO-AUTH", ""), requestOptions{})
	p.OmitAuth = true
	return []caseSpec{{name: "Request without credentials", payload: p, expect: Expectation{StatusCodes: []int{401, 403}}}}
}

func ruleOtherUser(s *endpointSpec) []caseSpec {
	if !s.authRequired || !s.hasPathParams() {
		return nil
	}
	p := s.request(s.values("SEC-OTHER-USER", ""), requestOptions{})
	p.UseOtherUserAuth = true
	return []caseSpec{{
		name:    fmt.Sprintf("Access resource %s with another user's credentials", strings.Join(s.pathParamNames(), ", ")),
		payload: p,
		expect:  Expectation{StatusCodes: []int{403, 404}},
	}}
}

// injectStrings replaces every string-typed input with payload. Returns false
// if the request has no string inputs to inject into.
func (s *endpointSpec) injectStrings(p *TestCasePayload, payload string) bool {
	injected := false
	for _, param := range s.params {
		if param.Schema == nil || param.Schema.Value == nil || primaryType(param.Schema.Value) != "string" {
			continue
		}
		setParam(p, param.In, param.Name, payload)
		p.PinnedParams = append(p.PinnedParams, param.Name)
		injected = true
	}
	if body, ok := p.Body.(map[string]any); ok {
		if obj := s.bodyObject(); obj != nil {
			for _, name := range sortedPropertyNames(obj) {
				prop := obj.Properties[name].Value
				if _, present := body[name]; present && prop != nil && primaryType(prop) == "string" && len(prop.Enum) == 0 {
					body[name] = payload
					injected = true
				}
			}
		}
	}
	sort.Strings(p.PinnedParams)
	return injected
}

func ruleSQLInjection(s *endpointSpec) []caseSpec {
	p := s.request(s.values("SEC-SQL-INJECTION", ""), requestOptions{})
	if !s.injectStrings(&p, sqlInjectionPayload) {
		return nil
	}
	return []caseSpec{{name: "SQL injection payload in string inputs", payload: p, expect: Expectation{BelowStatus: 500}}}
}

func ruleXSS(s *endpointSpec) []caseSpec {
	p := s.request(s.values("SEC-XSS", ""), requestOptions{})
	if !s.injectStrings(&p, xssPayload) {
		return nil
	}
	return []caseSpec{{
		name:    "Script payload in string inputs",
		payload: p,
		expect:  Expectation{BelowStatus: 500, NotReflected: xssPayload},
	}}
}

func ruleOversized(s *endpointSpec) []caseSpec {
	switch s.method {
	case "POST", "PUT", "PATCH":
	default:
		return nil
	}
	p := s.request(s.values("SEC-OVERSIZED-BODY", ""), requestOptions{})
	p.Body = nil
	p.ContentType = "application/json"
	p.IsOversizedProbe = true
	p.OversizedBytes = oversizedProbeBytes
	return []caseSpec{{name: "5 MB request body", payload: p, expect: Expectation{StatusClasses: []int{4}}}}
}

func ruleRateLimit(s *endpointSpec) []caseSpec {
	if s.method != "POST" || !authLikePath.MatchString(s.path) {
		return nil
	}
	p := s.request(s.values("SEC-RATE-LIMIT", ""), requestOptions{})
	p.IsRateLimitProbe = true
	p.RateLimitProbes = rateLimitProbeRequests
	return []caseSpec{{
		name:    fmt.Sprintf("%d rapid requests to an authentication endpoint", rateLimitProbeRequests),
		payload: p,
		expect:  Expectation{StatusCodes: []int{429}},
	}}
}
