package generator

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/parser"
)

var update = flag.Bool("update", false, "rewrite golden files")

// endpointFromSpec parses an OpenAPI document and returns its endpoints as models.
func endpointsFromSpec(t *testing.T, spec string) []models.Endpoint {
	t.Helper()
	parsed, err := parser.NewParser().Parse(context.Background(), []byte(spec))
	if err != nil {
		t.Fatalf("parse spec: %v", err)
	}
	out := make([]models.Endpoint, 0, len(parsed.Endpoints))
	for _, ep := range parsed.Endpoints {
		out = append(out, models.Endpoint{
			ID:                 uuid.New(),
			Method:             ep.Method,
			Path:               ep.Path,
			AuthRequired:       ep.AuthRequired,
			ParametersJSON:     datatypes.JSON(ep.ParametersJSON),
			RequestSchemaJSON:  datatypes.JSON(ep.RequestSchemaJSON),
			ResponseSchemaJSON: datatypes.JSON(ep.ResponseSchemaJSON),
		})
	}
	return out
}

func generate(t *testing.T, ep models.Endpoint) []models.TestCase {
	t.Helper()
	cases, err := NewGenerator().Generate(context.Background(), ep)
	if err != nil {
		t.Fatalf("Generate(%s %s): %v", ep.Method, ep.Path, err)
	}
	return cases
}

// goldenCase is the persisted, deterministic part of a test case.
type goldenCase struct {
	Endpoint    string          `json:"endpoint"`
	RuleID      string          `json:"rule_id"`
	CaseKey     string          `json:"case_key"`
	Name        string          `json:"name"`
	Category    string          `json:"category"`
	Expectation json.RawMessage `json:"expectation"`
	Payload     json.RawMessage `json:"payload"`
}

func goldenFor(t *testing.T, spec string) []byte {
	t.Helper()
	var out []goldenCase
	for _, ep := range endpointsFromSpec(t, spec) {
		for _, tc := range generate(t, ep) {
			out = append(out, goldenCase{
				Endpoint:    strings.ToUpper(ep.Method) + " " + ep.Path,
				RuleID:      tc.RuleID,
				CaseKey:     tc.CaseKey,
				Name:        tc.Name,
				Category:    string(tc.Category),
				Expectation: json.RawMessage(tc.ExpectationJSON),
				Payload:     json.RawMessage(tc.PayloadJSON),
			})
		}
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

func TestGenerate_GoldenPetstore(t *testing.T) {
	spec, err := os.ReadFile(filepath.Join("..", "..", "examples", "petstore-v1.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := goldenFor(t, string(spec))
	goldenPath := filepath.Join("testdata", "petstore-v1.golden.json")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden (run `go test ./internal/generator -update`): %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("generated cases differ from %s; if intended, run `go test ./internal/generator -update` and review the diff", goldenPath)
	}
}

func TestGenerate_IsDeterministic(t *testing.T) {
	spec, err := os.ReadFile(filepath.Join("..", "..", "examples", "petstore-v2.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if a, b := goldenFor(t, string(spec)), goldenFor(t, string(spec)); string(a) != string(b) {
		t.Fatal("generating twice from the same spec must give identical cases")
	}
}

const richSpec = `openapi: 3.0.3
info: {title: t, version: "1"}
security: [{bearer: []}]
components:
  securitySchemes:
    bearer: {type: http, scheme: bearer}
  schemas:
    Base:
      type: object
      required: [name]
      properties:
        id: {type: string, format: uuid, readOnly: true}
        name: {type: string, minLength: 2, maxLength: 5}
    Pet:
      allOf:
        - $ref: '#/components/schemas/Base'
        - type: object
          required: [age]
          properties:
            age: {type: integer, minimum: 0, exclusiveMaximum: true, maximum: 30}
            kind: {type: string, enum: [cat, dog]}
            tags: {type: array, items: {type: string}, maxItems: 2}
            ownerId: {type: string, format: uuid}
paths:
  /pets:
    get:
      security: []
      parameters:
        - {name: limit, in: query, schema: {type: integer, minimum: 1, maximum: 100}}
        - {name: status, in: query, required: true, schema: {type: string, enum: [open, closed]}}
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema: {type: array, items: {$ref: '#/components/schemas/Pet'}}
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Pet'}
      responses:
        "201": {description: created}
        "422": {description: invalid}
  /pets/{petId}:
    get:
      parameters:
        - {name: petId, in: path, required: true, schema: {type: integer, minimum: 1}}
      responses:
        "200": {description: ok}
        "404": {description: missing}
  /auth/login:
    post:
      security: []
      requestBody:
        content:
          application/json:
            schema:
              type: object
              required: [username, password]
              properties:
                username: {type: string}
                password: {type: string, format: password}
      responses:
        "200": {description: ok}
`

func casesByEndpoint(t *testing.T) map[string][]models.TestCase {
	t.Helper()
	out := map[string][]models.TestCase{}
	for _, ep := range endpointsFromSpec(t, richSpec) {
		out[strings.ToUpper(ep.Method)+" "+ep.Path] = generate(t, ep)
	}
	return out
}

func findRule(cases []models.TestCase, ruleID string) []models.TestCase {
	var out []models.TestCase
	for _, c := range cases {
		if c.RuleID == ruleID {
			out = append(out, c)
		}
	}
	return out
}

func payloadOf(t *testing.T, tc models.TestCase) TestCasePayload {
	t.Helper()
	var p TestCasePayload
	if err := json.Unmarshal(tc.PayloadJSON, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func expectOf(t *testing.T, tc models.TestCase) Expectation {
	t.Helper()
	return ParseExpectation(tc.ExpectationJSON, tc.ExpectedStatus)
}

func TestGenerate_PositiveUsesDocumentedSuccessCodes(t *testing.T) {
	all := casesByEndpoint(t)

	post := findRule(all["POST /pets"], "POS-VALID")
	if len(post) != 1 {
		t.Fatalf("POS-VALID cases = %d", len(post))
	}
	e := expectOf(t, post[0])
	if !e.MatchStatus(201) || e.MatchStatus(200) || !e.ValidateBody {
		t.Fatalf("POST expectation = %+v, want exactly documented 201 with body validation", e)
	}

	body := payloadOf(t, post[0]).Body.(map[string]any)
	if _, ok := body["id"]; ok {
		t.Error("readOnly property must not be sent")
	}
	if body["name"] != "sampl" || body["kind"] != "cat" { // "sample" truncated to maxLength 5
		t.Errorf("allOf-merged body = %v", body)
	}
	if age, _ := body["age"].(float64); age != 1 {
		t.Errorf("age = %v, want 1", body["age"])
	}

	byID := expectOf(t, findRule(all["GET /pets/{petId}"], "POS-VALID")[0])
	if !byID.MatchStatus(200) || !byID.MatchStatus(404) {
		t.Fatalf("resource GET expectation = %+v, want 200 and documented 404", byID)
	}
	if !payloadOf(t, findRule(all["GET /pets/{petId}"], "POS-VALID")[0]).UseVariables {
		t.Error("positive cases must allow project variables (real IDs)")
	}
}

func TestGenerate_NegativeCasesExpectAny4xx(t *testing.T) {
	all := casesByEndpoint(t)
	missing := findRule(all["POST /pets"], "NEG-MISSING-FIELD")
	names := map[string]bool{}
	for _, c := range missing {
		names[c.Name] = true
		e := expectOf(t, c)
		if !e.MatchStatus(400) || !e.MatchStatus(422) || e.MatchStatus(201) || e.MatchStatus(500) {
			t.Fatalf("negative expectation = %+v, want any 4xx only", e)
		}
	}
	if !names["Missing required body field `name`"] || !names["Missing required body field `age`"] || len(missing) != 2 {
		t.Fatalf("missing-field cases = %v, want one per required field (allOf merged)", names)
	}

	if got := findRule(all["GET /pets"], "NEG-MISSING-PARAM"); len(got) != 1 || payloadOf(t, got[0]).QueryParams["status"] != "" {
		t.Fatalf("missing-param cases = %+v", got)
	}
	enum := findRule(all["GET /pets"], "NEG-INVALID-ENUM")
	if len(enum) != 1 || payloadOf(t, enum[0]).QueryParams["status"] != "testbud-invalid-enum-value" {
		t.Fatalf("invalid-enum cases = %+v", enum)
	}

	wrongParam := findRule(all["GET /pets/{petId}"], "NEG-WRONG-TYPE-PARAM")
	if len(wrongParam) != 1 {
		t.Fatalf("wrong-type param cases = %d", len(wrongParam))
	}
	p := payloadOf(t, wrongParam[0])
	if p.PathParams["petId"] != "not-a-number" || !p.IsPinned("petId") {
		t.Fatalf("wrong-type petId payload = %+v; the bad value must be pinned against variables", p)
	}
	if len(findRule(all["GET /pets"], "NEG-WRONG-TYPE-PARAM")) != 1 {
		t.Fatal("only the integer `limit` (not the string `status`) gets a wrong-type case")
	}

	if m := findRule(all["POST /pets"], "NEG-MALFORMED-JSON"); len(m) != 1 || payloadOf(t, m[0]).RawBody == nil {
		t.Fatal("JSON bodies need a malformed-JSON case with a raw body")
	}
	if len(findRule(all["GET /pets"], "NEG-MALFORMED-JSON")) != 0 {
		t.Fatal("no malformed-JSON case without a body")
	}
}

func TestGenerate_BoundariesTargetOneFieldEach(t *testing.T) {
	all := casesByEndpoint(t)
	got := map[string]any{}
	for _, c := range findRule(all["POST /pets"], "BND-RANGE") {
		got[c.Name] = payloadOf(t, c).Body.(map[string]any)["age"]
	}
	want := map[string]float64{
		"Body field `age` at minimum (0)":     0,
		"Body field `age` below minimum (-1)": -1,
		"Body field `age` at maximum (29)":    29, // exclusiveMaximum: 30
		"Body field `age` above maximum (30)": 30,
	}
	for name, v := range want {
		if got[name] != v {
			t.Errorf("%s: age = %v, want %v (all: %v)", name, got[name], v, got)
		}
	}

	for _, c := range findRule(all["POST /pets"], "BND-LENGTH") {
		body := payloadOf(t, c).Body.(map[string]any)
		name := body["name"].(string)
		switch c.Name {
		case "Body field `name` below minLength (1)":
			if name != "a" || !expectOf(t, c).MatchStatus(422) {
				t.Errorf("below minLength case: %q %+v", name, expectOf(t, c))
			}
		case "Body field `name` at maxLength (5)":
			if name != "aaaaa" || !expectOf(t, c).MatchStatus(201) {
				t.Errorf("at maxLength case: %q %+v", name, expectOf(t, c))
			}
		}
	}

	items := findRule(all["POST /pets"], "BND-ITEMS")
	if len(items) != 1 || len(payloadOf(t, items[0]).Body.(map[string]any)["tags"].([]any)) != 3 {
		t.Fatalf("maxItems case = %+v", items)
	}
}

func TestGenerate_SecurityRules(t *testing.T) {
	all := casesByEndpoint(t)

	if len(findRule(all["GET /pets"], "SEC-NO-AUTH")) != 0 {
		t.Error("public endpoint (security: []) must not get a no-auth case")
	}
	noAuth := findRule(all["POST /pets"], "SEC-NO-AUTH")
	if len(noAuth) != 1 || !payloadOf(t, noAuth[0]).OmitAuth || !expectOf(t, noAuth[0]).MatchStatus(403) {
		t.Fatalf("no-auth case = %+v", noAuth)
	}

	if len(findRule(all["POST /pets"], "SEC-OTHER-USER")) != 0 {
		t.Error("collection endpoints must not get an other-user case")
	}
	if len(findRule(all["GET /pets/{petId}"], "SEC-OTHER-USER")) != 1 {
		t.Error("resource endpoints need an other-user case")
	}

	sqli := findRule(all["POST /pets"], "SEC-SQL-INJECTION")
	if len(sqli) != 1 {
		t.Fatal("missing SQL injection case")
	}
	if e := expectOf(t, sqli[0]); !e.MatchStatus(200) || !e.MatchStatus(422) || e.MatchStatus(500) {
		t.Fatalf("injection expectation = %+v, want anything below 500", e)
	}
	body := payloadOf(t, sqli[0]).Body.(map[string]any)
	if body["name"] != sqlInjectionPayload || body["kind"] == sqlInjectionPayload {
		t.Fatalf("injection must hit free-text strings only (not enums): %v", body)
	}
	if len(findRule(all["GET /pets/{petId}"], "SEC-SQL-INJECTION")) != 0 {
		t.Error("no injection case when there are no string inputs")
	}

	if len(findRule(all["POST /auth/login"], "SEC-RATE-LIMIT")) != 1 || len(findRule(all["POST /pets"], "SEC-RATE-LIMIT")) != 0 {
		t.Error("rate-limit probes only target authentication-like endpoints")
	}
	if len(findRule(all["GET /pets"], "SEC-OVERSIZED-BODY")) != 0 || len(findRule(all["POST /pets"], "SEC-OVERSIZED-BODY")) != 1 {
		t.Error("oversized-body probes only target POST/PUT/PATCH")
	}
}

func TestGenerate_CaseKeysAreStableAndUnique(t *testing.T) {
	first := casesByEndpoint(t)
	second := casesByEndpoint(t)
	for endpoint, cases := range first {
		seen := map[string]bool{}
		for i, c := range cases {
			if c.RuleID == "" || c.Name == "" || len(c.CaseKey) != 24 {
				t.Fatalf("%s: incomplete case %+v", endpoint, c)
			}
			if seen[c.CaseKey] {
				t.Fatalf("%s: duplicate case key for %s", endpoint, c.Name)
			}
			seen[c.CaseKey] = true
			if second[endpoint][i].CaseKey != c.CaseKey {
				t.Fatalf("%s: case key changed between generations", endpoint)
			}
		}
	}
}

func TestGenerate_DeterministicUUIDs(t *testing.T) {
	all := casesByEndpoint(t)
	a := payloadOf(t, findRule(all["POST /pets"], "POS-VALID")[0]).Body.(map[string]any)["ownerId"]
	if _, err := uuid.Parse(a.(string)); err != nil {
		t.Fatalf("ownerId = %v, want a UUID", a)
	}
	b := payloadOf(t, findRule(casesByEndpoint(t)["POST /pets"], "POS-VALID")[0]).Body.(map[string]any)["ownerId"]
	if a != b {
		t.Fatal("format: uuid values must be deterministic")
	}
}

func TestGenerate_MalformedEndpointJSON(t *testing.T) {
	for _, ep := range []models.Endpoint{
		{Method: "GET", Path: "/x", ParametersJSON: datatypes.JSON(`{not json`)},
		{Method: "POST", Path: "/x", RequestSchemaJSON: datatypes.JSON(`[1,`)},
	} {
		if _, err := NewGenerator().Generate(context.Background(), ep); err == nil {
			t.Errorf("expected error for malformed endpoint JSON %+v", ep)
		}
	}
}

func TestGenerate_EmptyEndpointStillHasPositiveCase(t *testing.T) {
	cases := generate(t, models.Endpoint{Method: "GET", Path: "/health"})
	if len(findRule(cases, "POS-VALID")) != 1 {
		t.Fatal("every endpoint gets a positive case")
	}
	if e := expectOf(t, findRule(cases, "POS-VALID")[0]); !e.MatchStatus(204) || e.MatchStatus(400) {
		t.Fatalf("undocumented responses → any 2xx, got %+v", e)
	}
	for _, c := range cases {
		if c.Category == models.CategorySecurity && payloadOf(t, c).OmitAuth {
			t.Fatal("no auth probes for an endpoint without auth")
		}
	}
}

func TestExpectation(t *testing.T) {
	cases := []struct {
		e        Expectation
		accept   []int
		reject   []int
		describe string
	}{
		{Expectation{StatusCodes: []int{201}}, []int{201}, []int{200, 400}, "201"},
		{Expectation{StatusClasses: []int{4}}, []int{400, 404, 422}, []int{200, 500}, "4xx"},
		{Expectation{StatusCodes: []int{401, 403}}, []int{401, 403}, []int{200, 404}, "401 | 403"},
		{Expectation{BelowStatus: 500}, []int{200, 400, 499}, []int{0, 500, 503}, "< 500"},
	}
	for _, c := range cases {
		for _, code := range c.accept {
			if !c.e.MatchStatus(code) {
				t.Errorf("%s should accept %d", c.describe, code)
			}
		}
		for _, code := range c.reject {
			if c.e.MatchStatus(code) {
				t.Errorf("%s should reject %d", c.describe, code)
			}
		}
		if got := c.e.Describe(); got != c.describe {
			t.Errorf("Describe() = %q, want %q", got, c.describe)
		}
	}
	legacy := ParseExpectation(nil, 418)
	if !legacy.MatchStatus(418) || legacy.MatchStatus(200) {
		t.Errorf("legacy expectation = %+v", legacy)
	}
}
