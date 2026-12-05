package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/UjjwalVandur/TestBud/internal/generator"
	"github.com/UjjwalVandur/TestBud/internal/models"
	"github.com/UjjwalVandur/TestBud/internal/netguard"
)

const (
	defaultTimeout          = 10 * time.Second
	defaultRateLimitProbes  = 30
	maxRateLimitProbes      = 100
	defaultOversizedBytes   = 5 << 20 // 5 MB
	maxResponseBodyRead     = 256 << 10
	maxResponseSnippetBytes = 512
	maxFailureReasons       = 5
	maxReasonLength         = 300
)

// ErrSkipped is returned when a test case cannot run with the given run
// configuration (e.g. an other-user probe without alt_auth_headers). Skipped
// cases are counted but not recorded as failures.
var ErrSkipped = errors.New("test case skipped")

// ExecutionInput holds everything the executor needs to run a single test case.
type ExecutionInput struct {
	TargetURL      string
	Endpoint       models.Endpoint
	TestCase       models.TestCase
	AuthHeaders    map[string]string // Standard auth headers for the target API.
	AltAuthHeaders map[string]string // Alternative user's auth headers (authz boundary tests).
	// Variables replace generated parameter values with the same name
	// (project variables merged with per-run overrides).
	Variables map[string]string
}

// Executor executes individual API test cases against a target server.
type Executor struct {
	client *http.Client
}

// NewExecutor creates an Executor whose outbound requests are restricted by
// the given network policy (see package netguard). Redirects are not followed,
// so a test observes the target's actual response status.
func NewExecutor(policy netguard.Policy) *Executor {
	return &Executor{
		client: policy.NewHTTPClient(defaultTimeout),
	}
}

// response is what the executor observed for one request.
type response struct {
	status      int
	contentType string
	body        []byte
	elapsedMs   int64
	netErr      error
}

// Execute runs a single test case and returns an Execution result.
func (e *Executor) Execute(ctx context.Context, input ExecutionInput) (models.Execution, error) {
	var payload generator.TestCasePayload
	if len(input.TestCase.PayloadJSON) > 0 {
		if err := json.Unmarshal(input.TestCase.PayloadJSON, &payload); err != nil {
			return models.Execution{}, fmt.Errorf("unmarshal payload: %w", err)
		}
	}
	if payload.UseOtherUserAuth && len(input.AltAuthHeaders) == 0 {
		return models.Execution{}, ErrSkipped
	}
	applyVariables(&payload, input.Variables)
	expect := generator.ParseExpectation(input.TestCase.ExpectationJSON, input.TestCase.ExpectedStatus)

	var resp response
	var err error
	if payload.IsRateLimitProbe {
		resp, err = e.rateLimitProbe(ctx, input, payload)
	} else {
		resp, err = e.send(ctx, input, payload)
	}
	if err != nil {
		return models.Execution{}, err
	}

	reasons := evaluate(expect, resp, input.Endpoint, payload, len(input.AuthHeaders) > 0)
	exec := models.Execution{
		TestCaseID:   input.TestCase.ID,
		ActualStatus: resp.status,
		ResponseMs:   resp.elapsedMs,
		Passed:       len(reasons) == 0,
	}
	if !exec.Passed {
		if raw, mErr := json.Marshal(reasons); mErr == nil {
			exec.FailureReasons = raw
		}
		exec.ResponseSnippet = snippet(resp.body)
	}
	return exec, nil
}

// send builds and sends one request. Network failures are returned as a
// response with status 0 (a test failure); cancellation and policy blocks are
// returned as errors (nothing to record).
func (e *Executor) send(ctx context.Context, input ExecutionInput, payload generator.TestCasePayload) (response, error) {
	req, err := buildRequest(ctx, input, payload)
	if err != nil {
		return response{}, fmt.Errorf("build request: %w", err)
	}

	start := time.Now()
	resp, err := e.client.Do(req)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		if netguard.IsBlocked(err) {
			return response{}, fmt.Errorf("send request: %w", err)
		}
		// The run was cancelled (client gone, or aborted after a blocked
		// destination): this request has no meaningful result to record.
		if ctx.Err() != nil {
			return response{}, fmt.Errorf("send request: %w", ctx.Err())
		}
		return response{elapsedMs: elapsed, netErr: err}, nil
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyRead))
	_, _ = io.Copy(io.Discard, resp.Body) // drain to allow connection reuse
	return response{
		status:      resp.StatusCode,
		contentType: resp.Header.Get("Content-Type"),
		body:        body,
		elapsedMs:   elapsed,
	}, nil
}

// rateLimitProbe sends up to N sequential requests and returns the first 429
// (or the last response if the target never rate-limits).
func (e *Executor) rateLimitProbe(ctx context.Context, input ExecutionInput, payload generator.TestCasePayload) (response, error) {
	n := payload.RateLimitProbes
	if n <= 0 {
		n = defaultRateLimitProbes
	}
	if n > maxRateLimitProbes {
		n = maxRateLimitProbes
	}
	var last response
	for i := 0; i < n; i++ {
		if err := ctx.Err(); err != nil {
			return response{}, err
		}
		resp, err := e.send(ctx, input, payload)
		if err != nil {
			return response{}, fmt.Errorf("rate limit probe request %d: %w", i+1, err)
		}
		last = resp
		if resp.status == http.StatusTooManyRequests {
			return resp, nil
		}
	}
	return last, nil
}

// applyVariables replaces generated parameter values with variables of the
// same name, except parameters pinned by the test case.
func applyVariables(p *generator.TestCasePayload, vars map[string]string) {
	if !p.UseVariables || len(vars) == 0 {
		return
	}
	for _, params := range []map[string]string{p.PathParams, p.QueryParams, p.Headers} {
		for name := range params {
			if v, ok := vars[name]; ok && !p.IsPinned(name) {
				params[name] = v
			}
		}
	}
}

// buildRequest constructs the http.Request from the endpoint, payload, and auth config.
func buildRequest(ctx context.Context, input ExecutionInput, payload generator.TestCasePayload) (*http.Request, error) {
	reqPath := input.Endpoint.Path
	for name, val := range payload.PathParams {
		reqPath = strings.ReplaceAll(reqPath, "{"+name+"}", url.PathEscape(val))
	}
	fullURL, err := url.JoinPath(input.TargetURL, reqPath)
	if err != nil {
		return nil, fmt.Errorf("join url path: %w", err)
	}
	if len(payload.QueryParams) > 0 {
		parsed, err := url.Parse(fullURL)
		if err != nil {
			return nil, fmt.Errorf("parse url: %w", err)
		}
		q := parsed.Query()
		for k, v := range payload.QueryParams {
			q.Set(k, v)
		}
		parsed.RawQuery = q.Encode()
		fullURL = parsed.String()
	}

	contentType := payload.ContentType
	if contentType == "" {
		contentType = "application/json"
	}
	var body io.Reader
	switch {
	case payload.IsOversizedProbe:
		size := payload.OversizedBytes
		if size <= 0 || size > defaultOversizedBytes {
			size = defaultOversizedBytes
		}
		body = bytes.NewReader(bytes.Repeat([]byte("X"), size))
	case payload.RawBody != nil:
		body = strings.NewReader(*payload.RawBody)
	case payload.Body != nil:
		encoded, err := encodeBody(contentType, payload.Body)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, strings.ToUpper(input.Endpoint.Method), fullURL, body)
	if err != nil {
		return nil, fmt.Errorf("new request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json, */*;q=0.5")
	req.Header.Set("User-Agent", "TestBud/2")

	for k, v := range payload.Headers {
		req.Header.Set(k, v)
	}
	if !payload.OmitAuth {
		authHeaders := input.AuthHeaders
		if payload.UseOtherUserAuth {
			authHeaders = input.AltAuthHeaders
		}
		for k, v := range authHeaders {
			req.Header.Set(k, v)
		}
	}
	return req, nil
}

func encodeBody(contentType string, v any) ([]byte, error) {
	if strings.HasPrefix(contentType, "application/x-www-form-urlencoded") {
		form := url.Values{}
		if obj, ok := v.(map[string]any); ok {
			for k, val := range obj {
				form.Set(k, fmt.Sprint(val))
			}
		}
		return []byte(form.Encode()), nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal body: %w", err)
	}
	return b, nil
}

// evaluate checks a response against the expectation and returns the
// reasons it failed (empty when it passed).
func evaluate(expect generator.Expectation, resp response, endpoint models.Endpoint, payload generator.TestCasePayload, authProvided bool) []string {
	if resp.netErr != nil {
		return []string{truncate("request failed: " + resp.netErr.Error())}
	}

	var reasons []string
	if !expect.MatchStatus(resp.status) {
		reason := fmt.Sprintf("expected status %s, got %d", expect.Describe(), resp.status)
		switch {
		case resp.status == http.StatusNotFound && len(payload.PathParams) > 0 && payload.UseVariables:
			reason += fmt.Sprintf(" — if the resource should exist, set project variables for %s to real IDs",
				strings.Join(sortedKeys(payload.PathParams), ", "))
		case (resp.status == http.StatusUnauthorized || resp.status == http.StatusForbidden) &&
			!payload.OmitAuth && !payload.UseOtherUserAuth && !authProvided:
			reason += " — the endpoint requires authentication; pass auth_headers for the run"
		}
		reasons = append(reasons, reason)
		return reasons // further checks are meaningless for the wrong status
	}

	if expect.NotReflected != "" && isHTML(resp.contentType) && bytes.Contains(resp.body, []byte(expect.NotReflected)) {
		reasons = append(reasons, "injected script is reflected unescaped in an HTML response (possible XSS)")
	}

	if expect.ValidateBody {
		reasons = append(reasons, validateBody(resp, json.RawMessage(endpoint.ResponseSchemaJSON))...)
	}
	if len(reasons) > maxFailureReasons {
		reasons = append(reasons[:maxFailureReasons], fmt.Sprintf("…and %d more", len(reasons)-maxFailureReasons))
	}
	return reasons
}

// validateBody checks the body against the schema documented for its status.
func validateBody(resp response, responsesJSON json.RawMessage) []string {
	schema, ok := generator.DocumentedSchema(responsesJSON, resp.status)
	if !ok {
		return nil // nothing documented to validate against
	}
	if len(bytes.TrimSpace(resp.body)) == 0 {
		return []string{"documented a JSON response body, got an empty body"}
	}
	if !isJSON(resp.contentType) {
		return []string{fmt.Sprintf("documented a JSON response, got Content-Type %q", resp.contentType)}
	}
	var value any
	if err := json.Unmarshal(resp.body, &value); err != nil {
		if len(resp.body) >= maxResponseBodyRead {
			return nil // body exceeded what we read; cannot validate a truncated document
		}
		return []string{"response body is not valid JSON"}
	}
	err := schema.VisitJSON(value, openapi3.VisitAsResponse(), openapi3.MultiErrors())
	if err == nil {
		return nil
	}
	var reasons []string
	var multi openapi3.MultiError
	if errors.As(err, &multi) {
		for _, e := range multi {
			reasons = append(reasons, truncate("response does not match schema: "+schemaErrorText(e)))
		}
	} else {
		reasons = append(reasons, truncate("response does not match schema: "+schemaErrorText(err)))
	}
	return reasons
}

func schemaErrorText(err error) string {
	var se *openapi3.SchemaError
	if errors.As(err, &se) {
		path := strings.Join(se.JSONPointer(), ".")
		if path == "" {
			path = "(root)"
		}
		return path + ": " + se.Reason
	}
	return err.Error()
}

func isJSON(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mt = strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	}
	return mt == "application/json" || strings.HasSuffix(mt, "+json")
}

func isHTML(contentType string) bool {
	return strings.Contains(strings.ToLower(contentType), "text/html")
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func truncate(s string) string {
	if len(s) <= maxReasonLength {
		return s
	}
	return s[:maxReasonLength] + "…"
}

// snippet returns a bounded, valid-UTF-8 excerpt of a response body.
func snippet(body []byte) string {
	if len(body) > maxResponseSnippetBytes {
		body = body[:maxResponseSnippetBytes]
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(body), "�"))
}
