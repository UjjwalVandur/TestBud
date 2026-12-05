package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseFlagsAllRequired(t *testing.T) {
	args := []string{
		"--api-url", "http://localhost:8080",
		"--api-key", "test-key",
		"--project-id", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		"--version", "1.0.0",
		"--schema-file", "openapi.yaml",
		"--target-url", "http://staging.example.com",
	}

	cfg, err := parseFlags(args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.apiURL != "http://localhost:8080" {
		t.Errorf("api-url = %q, want %q", cfg.apiURL, "http://localhost:8080")
	}
	if cfg.apiKey != "test-key" {
		t.Errorf("api-key = %q, want %q", cfg.apiKey, "test-key")
	}
	if cfg.failThreshold != 100.0 {
		t.Errorf("fail-threshold = %f, want 100.0", cfg.failThreshold)
	}
}

func TestParseFlagsMissingRequired(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "missing all",
			args:    []string{},
			wantErr: "--api-url, --api-key, --project-id, --version, --schema-file, --target-url",
		},
		{
			name: "missing api-key only",
			args: []string{
				"--api-url", "http://localhost",
				"--project-id", "uuid",
				"--version", "1.0",
				"--schema-file", "f.yaml",
				"--target-url", "http://target",
			},
			wantErr: "--api-key",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseFlags(tt.args)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !bytes.Contains([]byte(err.Error()), []byte(tt.wantErr)) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestParseFlagsInvalidThreshold(t *testing.T) {
	args := []string{
		"--api-url", "http://localhost:8080",
		"--api-key", "key",
		"--project-id", "uuid",
		"--version", "1.0",
		"--schema-file", "f.yaml",
		"--target-url", "http://target",
		"--fail-threshold", "150",
	}

	_, err := parseFlags(args)
	if err == nil {
		t.Fatal("expected error for threshold > 100")
	}
}

func TestParseFlagsCustomThreshold(t *testing.T) {
	args := []string{
		"--api-url", "http://localhost:8080",
		"--api-key", "key",
		"--project-id", "uuid",
		"--version", "1.0",
		"--schema-file", "f.yaml",
		"--target-url", "http://target",
		"--fail-threshold", "80",
	}

	cfg, err := parseFlags(args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.failThreshold != 80.0 {
		t.Errorf("fail-threshold = %f, want 80.0", cfg.failThreshold)
	}
}

func TestPrintResultsAllPass(t *testing.T) {
	var buf bytes.Buffer

	upload := &uploadResult{
		SchemaID:      "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		EndpointCount: 3,
	}
	details := &executionListResult{
		Summary: executionSummary{
			Total:         10,
			Passed:        10,
			Failed:        0,
			AvgResponseMs: 42.5,
		},
		Executions: []executionItem{},
	}
	cfg := config{version: "1.0.0", failThreshold: 100}

	code := printResults(&buf, cfg, upload, details)
	if code != exitOK {
		t.Errorf("exit code = %d, want %d", code, exitOK)
	}
	if !bytes.Contains(buf.Bytes(), []byte("100.0%")) {
		t.Errorf("output should contain 100.0%%, got:\n%s", buf.String())
	}
}

func TestPrintResultsSomeFail(t *testing.T) {
	var buf bytes.Buffer

	upload := &uploadResult{
		SchemaID:      "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		EndpointCount: 2,
	}
	details := &executionListResult{
		Summary: executionSummary{
			Total:         10,
			Passed:        8,
			Failed:        2,
			AvgResponseMs: 55.0,
		},
		Executions: []executionItem{
			{Category: "negative", ExpectedStatus: 400, ActualStatus: 200, ResponseMs: 30, Passed: false},
			{Category: "security", Name: "Request without credentials", Expected: "401 | 403", ActualStatus: 200, ResponseMs: 15, Passed: false,
				FailureReasons: []string{"expected status 401 | 403, got 200"}},
		},
	}
	cfg := config{version: "2.0.0", failThreshold: 100}

	code := printResults(&buf, cfg, upload, details)
	if code != exitTestFail {
		t.Errorf("exit code = %d, want %d", code, exitTestFail)
	}
	output := buf.String()
	if !bytes.Contains([]byte(output), []byte("negative")) {
		t.Error("output should list the negative failure")
	}
	if !bytes.Contains([]byte(output), []byte("security")) {
		t.Error("output should list the security failure")
	}
	for _, want := range []string{"Request without credentials", "401 | 403", "expected status 401 | 403, got 200", "400"} {
		if !strings.Contains(output, want) {
			t.Errorf("output should contain %q:\n%s", want, output)
		}
	}
}

func TestPrintResultsCustomThresholdPass(t *testing.T) {
	var buf bytes.Buffer

	upload := &uploadResult{
		SchemaID:      "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		EndpointCount: 2,
	}
	details := &executionListResult{
		Summary: executionSummary{
			Total:  10,
			Passed: 9,
			Failed: 1,
		},
		Executions: []executionItem{
			{Category: "boundary", ExpectedStatus: 400, ActualStatus: 200, ResponseMs: 20, Passed: false},
		},
	}
	cfg := config{version: "1.0.0", failThreshold: 80}

	code := printResults(&buf, cfg, upload, details)
	if code != exitOK {
		t.Errorf("exit code = %d, want %d (90%% >= 80%% threshold)", code, exitOK)
	}
}

func TestRunMissingFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{}, &stdout, &stderr)
	if code != exitInfra {
		t.Errorf("exit code = %d, want %d", code, exitInfra)
	}
}

func init() { defaultPollInterval = 5 * time.Millisecond }

// fakeAPI simulates the TestBud API for one CLI invocation.
type fakeAPI struct {
	runID        string
	pollsToDone  int // GET /api/runs/:id returns "running" this many times
	finalStatus  string
	polls        int
	cancelled    bool
	gotRunFilter string
}

func (f *fakeAPI) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/schemas":
			_, _ = w.Write([]byte(`{"schema_id":"aaaaaaaa-0000-0000-0000-000000000000","endpoint_count":1}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/runs"):
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"run_id":"` + f.runID + `","status":"queued","planned_total":2}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/runs/"+f.runID:
			f.polls++
			if f.polls <= f.pollsToDone {
				_, _ = w.Write([]byte(`{"run_id":"` + f.runID + `","status":"running","planned_total":2,"total":1,"passed":1}`))
				return
			}
			_, _ = w.Write([]byte(`{"run_id":"` + f.runID + `","status":"` + f.finalStatus + `","planned_total":2,"total":2,"passed":2,"error":"boom"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/runs/"+f.runID+"/cancel":
			f.cancelled = true
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/executions"):
			f.gotRunFilter = r.URL.Query().Get("run_id")
			_, _ = w.Write([]byte(`{"summary":{"total":2,"passed":2,"failed":0},"executions":[{"passed":true},{"passed":true}]}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}
}

func runCLI(t *testing.T, api *fakeAPI, extra ...string) (int, string, string) {
	t.Helper()
	srv := httptest.NewServer(api.handler(t))
	defer srv.Close()
	schema := filepath.Join(t.TempDir(), "openapi.yaml")
	if err := os.WriteFile(schema, []byte("openapi: 3.0.3"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	args := append([]string{
		"--api-url", srv.URL, "--api-key", "k", "--project-id", "p", "--version", "1",
		"--schema-file", schema, "--target-url", "https://api.example.com",
	}, extra...)
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunWaitsForAsyncRunAndGatesOnIt(t *testing.T) {
	api := &fakeAPI{runID: "11111111-2222-3333-4444-555555555555", pollsToDone: 2, finalStatus: "completed"}
	code, out, errOut := runCLI(t, api)
	if code != exitOK {
		t.Fatalf("exit code = %d, stderr = %s", code, errOut)
	}
	if api.gotRunFilter != api.runID {
		t.Fatalf("details fetched with run_id=%q, want %q (must not use whole schema history)", api.gotRunFilter, api.runID)
	}
	if !strings.Contains(out, "1/2 tests executed") || !strings.Contains(out, "2/2 passed") {
		t.Fatalf("expected progress and summary in output:\n%s", out)
	}
}

func TestRunFailedRunIsInfraError(t *testing.T) {
	api := &fakeAPI{runID: "r1", finalStatus: "failed"}
	code, _, errOut := runCLI(t, api)
	if code != exitInfra || !strings.Contains(errOut, "run failed: boom") {
		t.Fatalf("exit code = %d, stderr = %q", code, errOut)
	}
}

func TestRunTimeoutCancelsRun(t *testing.T) {
	api := &fakeAPI{runID: "r2", pollsToDone: 1 << 30, finalStatus: "completed"}
	code, _, errOut := runCLI(t, api, "--timeout", "30ms")
	if code != exitInfra || !strings.Contains(errOut, "did not finish") {
		t.Fatalf("exit code = %d, stderr = %q", code, errOut)
	}
	if !api.cancelled {
		t.Fatal("a timed-out run must be cancelled")
	}
}
