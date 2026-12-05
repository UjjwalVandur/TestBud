package executor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"github.com/UjjwalVandur/TestBud/internal/generator"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/netguard"
)

const petResponses = `{
  "200": {"description": "ok", "content": {"application/json": {"schema": {
    "type": "object", "required": ["id", "name"],
    "properties": {"id": {"type": "integer"}, "name": {"type": "string"}}}}}},
  "404": {"description": "missing"}
}`

func v2Case(t *testing.T, payload generator.TestCasePayload, expect generator.Expectation) models.TestCase {
	t.Helper()
	p, _ := json.Marshal(payload)
	e, _ := json.Marshal(expect)
	return models.TestCase{ID: uuid.New(), PayloadJSON: p, ExpectationJSON: e, ExpectedStatus: expect.PrimaryStatus()}
}

func run(t *testing.T, handler http.HandlerFunc, path string, tc models.TestCase, mutate func(*ExecutionInput)) (models.Execution, []string) {
	t.Helper()
	srv := httptest.NewServer(handler)
	defer srv.Close()
	input := ExecutionInput{
		TargetURL: srv.URL,
		Endpoint:  models.Endpoint{Method: "GET", Path: path, ResponseSchemaJSON: datatypes.JSON(petResponses)},
		TestCase:  tc,
	}
	if mutate != nil {
		mutate(&input)
	}
	exec, err := NewExecutor(netguard.Policy{AllowPrivate: true}).Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	var reasons []string
	if len(exec.FailureReasons) > 0 {
		if err := json.Unmarshal(exec.FailureReasons, &reasons); err != nil {
			t.Fatal(err)
		}
	}
	return exec, reasons
}

func jsonHandler(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

var success = generator.Expectation{StatusCodes: []int{200}, ValidateBody: true}

func TestExecute_ValidResponsePasses(t *testing.T) {
	exec, reasons := run(t, jsonHandler(200, `{"id": 1, "name": "rex"}`), "/pets/1", v2Case(t, generator.TestCasePayload{}, success), nil)
	if !exec.Passed || len(reasons) != 0 || exec.ResponseSnippet != "" {
		t.Fatalf("exec = %+v reasons = %v; passing cases store no reasons or snippet", exec, reasons)
	}
}

func TestExecute_SchemaViolationFails(t *testing.T) {
	exec, reasons := run(t, jsonHandler(200, `{"id": "one"}`), "/pets/1", v2Case(t, generator.TestCasePayload{}, success), nil)
	if exec.Passed {
		t.Fatal("a body violating the documented schema must fail")
	}
	joined := strings.Join(reasons, "\n")
	if !strings.Contains(joined, "id") || !strings.Contains(joined, "name") {
		t.Fatalf("reasons should name the offending fields, got %v", reasons)
	}
	if !strings.Contains(exec.ResponseSnippet, `"one"`) {
		t.Fatalf("snippet = %q", exec.ResponseSnippet)
	}
}

func TestExecute_ContentTypeAndEmptyBody(t *testing.T) {
	html := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<p>hi</p>")
	}
	if exec, reasons := run(t, html, "/pets/1", v2Case(t, generator.TestCasePayload{}, success), nil); exec.Passed || !strings.Contains(reasons[0], "Content-Type") {
		t.Fatalf("non-JSON response to a JSON contract: %+v %v", exec, reasons)
	}
	empty := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }
	if exec, reasons := run(t, empty, "/pets/1", v2Case(t, generator.TestCasePayload{}, success), nil); exec.Passed || !strings.Contains(reasons[0], "empty body") {
		t.Fatalf("empty body for documented JSON: %+v %v", exec, reasons)
	}
}

func TestExecute_UndocumentedStatusBodyIsNotValidated(t *testing.T) {
	e := generator.Expectation{StatusClasses: []int{4}, ValidateBody: true}
	exec, _ := run(t, jsonHandler(422, `whatever`), "/pets/1", v2Case(t, generator.TestCasePayload{}, e), nil)
	if !exec.Passed {
		t.Fatal("422 is not documented, so its body has no schema to violate")
	}
}

func TestExecute_StatusMismatchWith404Hint(t *testing.T) {
	payload := generator.TestCasePayload{PathParams: map[string]string{"petId": "1"}, UseVariables: true}
	exec, reasons := run(t, jsonHandler(404, `{}`), "/pets/{petId}", v2Case(t, payload, generator.Expectation{StatusCodes: []int{200}}), nil)
	if exec.Passed || !strings.Contains(reasons[0], "expected status 200, got 404") || !strings.Contains(reasons[0], "petId") {
		t.Fatalf("reasons = %v, want status mismatch plus a variables hint", reasons)
	}
}

func TestExecute_VariablesReplaceUnpinnedParams(t *testing.T) {
	var gotPath, gotQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.Query().Get("limit")
		w.WriteHeader(204)
	}
	payload := generator.TestCasePayload{
		PathParams:   map[string]string{"petId": "1"},
		QueryParams:  map[string]string{"limit": "not-a-number"},
		UseVariables: true,
		PinnedParams: []string{"limit"},
	}
	run(t, h, "/pets/{petId}", v2Case(t, payload, generator.Expectation{StatusClasses: []int{2}}), func(in *ExecutionInput) {
		in.Variables = map[string]string{"petId": "42", "limit": "10"}
	})
	if gotPath != "/pets/42" || gotQuery != "not-a-number" {
		t.Fatalf("path = %s, limit = %s; want variable for petId and the pinned bad limit kept", gotPath, gotQuery)
	}
}

func TestExecute_RawBodyAndFormEncoding(t *testing.T) {
	var gotBody, gotType string
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody, gotType = string(b), r.Header.Get("Content-Type")
		w.WriteHeader(400)
	}
	raw := `{"broken":`
	run(t, h, "/pets", v2Case(t, generator.TestCasePayload{RawBody: &raw}, generator.Expectation{StatusClasses: []int{4}}), nil)
	if gotBody != raw || gotType != "application/json" {
		t.Fatalf("raw body = %q (%s)", gotBody, gotType)
	}

	form := generator.TestCasePayload{Body: map[string]any{"user": "a b"}, ContentType: "application/x-www-form-urlencoded"}
	run(t, h, "/login", v2Case(t, form, generator.Expectation{StatusClasses: []int{4}}), nil)
	if gotBody != "user=a+b" || gotType != "application/x-www-form-urlencoded" {
		t.Fatalf("form body = %q (%s)", gotBody, gotType)
	}
}

func TestExecute_OtherUserProbeSkippedWithoutAltAuth(t *testing.T) {
	tc := v2Case(t, generator.TestCasePayload{UseOtherUserAuth: true}, generator.Expectation{StatusCodes: []int{403, 404}})
	srv := httptest.NewServer(jsonHandler(200, `{}`))
	defer srv.Close()
	_, err := NewExecutor(netguard.Policy{AllowPrivate: true}).Execute(context.Background(), ExecutionInput{
		TargetURL: srv.URL, Endpoint: models.Endpoint{Method: "GET", Path: "/pets/1"}, TestCase: tc,
	})
	if !errors.Is(err, ErrSkipped) {
		t.Fatalf("err = %v, want ErrSkipped", err)
	}
}

func TestExecute_ReflectedXSS(t *testing.T) {
	const probe = `<script>alert("testbud")</script>`
	reflect := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<p>Hello "+r.URL.Query().Get("q")+"</p>")
	}
	payload := generator.TestCasePayload{QueryParams: map[string]string{"q": probe}}
	exec, reasons := run(t, reflect, "/search", v2Case(t, payload, generator.Expectation{BelowStatus: 500, NotReflected: probe}), nil)
	if exec.Passed || !strings.Contains(reasons[0], "XSS") {
		t.Fatalf("reflected script must fail: %v", reasons)
	}
}

func TestExecute_NetworkErrorIsRecordedFailure(t *testing.T) {
	exec, err := NewExecutor(netguard.Policy{AllowPrivate: true}).Execute(context.Background(), ExecutionInput{
		TargetURL: "http://127.0.0.1:1",
		Endpoint:  models.Endpoint{Method: "GET", Path: "/x"},
		TestCase:  v2Case(t, generator.TestCasePayload{}, success),
	})
	if err != nil || exec.Passed || exec.ActualStatus != 0 || len(exec.FailureReasons) == 0 {
		t.Fatalf("exec = %+v, err = %v; want a recorded failure with a reason", exec, err)
	}
}

func TestExecute_UnauthorizedHintWhenNoAuthHeaders(t *testing.T) {
	_, reasons := run(t, jsonHandler(401, `{}`), "/pets/1", v2Case(t, generator.TestCasePayload{}, generator.Expectation{StatusCodes: []int{204}}), nil)
	if len(reasons) != 1 || !strings.Contains(reasons[0], "auth_headers") {
		t.Fatalf("reasons = %v, want an auth_headers hint", reasons)
	}
	_, reasons = run(t, jsonHandler(401, `{}`), "/pets/1", v2Case(t, generator.TestCasePayload{}, generator.Expectation{StatusCodes: []int{204}}),
		func(in *ExecutionInput) { in.AuthHeaders = map[string]string{"Authorization": "Bearer x"} })
	if strings.Contains(reasons[0], "auth_headers") {
		t.Fatalf("no hint when credentials were supplied: %v", reasons)
	}
}
