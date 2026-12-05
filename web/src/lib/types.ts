/* ── TypeScript interfaces mirroring Go backend DTOs ── */

export interface SchemaListItem {
  schema_id: string;
  project_id: string;
  version: string;
  openapi_version: string;
  endpoint_count: number;
  uploaded_at: string;
}

export interface TestCaseDetail {
  id: string;
  category: string;
  /** Generation rule, e.g. NEG-MISSING-FIELD (empty for legacy cases). */
  rule_id: string;
  name: string;
  case_key: string;
  /** Accepted statuses, e.g. "201", "4xx", "< 500". */
  expected: string;
  validates_body: boolean;
  payload_json: Record<string, unknown> | null;
  expected_status: number;
}

export interface EndpointDetail {
  endpoint_id: string;
  method: string;
  path: string;
  auth_required: boolean;
  test_counts: Record<string, number>;
  total_tests: number;
}

export interface SchemaDetailResult {
  schema_id: string;
  project_id: string;
  version: string;
  openapi_version: string;
  uploaded_at: string;
  endpoints: EndpointDetail[];
  total_endpoints: number;
  total_test_cases: number;
}

export interface UploadSchemaResult {
  schema_id: string;
  schema_hash: string;
  openapi_version: string;
  endpoint_count: number;
}

export interface ExecutionItem {
  execution_id: string;
  run_id: string | null;
  rule_id: string;
  name: string;
  /** Accepted statuses, e.g. "201", "4xx". */
  expected: string;
  failure_reasons: string[];
  response_snippet?: string;
  test_case_id: string;
  category: string;
  expected_status: number;
  actual_status: number;
  response_ms: number;
  passed: boolean;
  ran_at: string;
}

export interface ExecutionSummary {
  total: number;
  passed: number;
  failed: number;
  avg_response_ms: number;
}

export interface ExecutionListResult {
  schema_id: string;
  summary: ExecutionSummary;
  executions: ExecutionItem[];
}

export interface ExecutionRunResult {
  run_id: string;
  schema_id: string;
  status: string;
  total: number;
  passed: number;
  failed: number;
  skipped: number;
}

export type RunStatus = "queued" | "running" | "completed" | "failed" | "cancelled";

export const isActiveRun = (status: RunStatus) => status === "queued" || status === "running";

export interface RunItem {
  run_id: string;
  schema_id: string;
  target_url: string;
  status: RunStatus;
  /** Test cases the run will execute; `total` counts those executed so far. */
  planned_total: number;
  total: number;
  passed: number;
  failed: number;
  skipped: number;
  error?: string;
  queued_at: string;
  started_at: string;
  finished_at: string | null;
}

export interface Project {
  id: string;
  name: string;
  created_at: string;
  /** Substituted into generated path/query/header parameters of the same name. */
  variables: Record<string, string>;
}

export interface ApiKeyItem {
  id: string;
  name: string;
  prefix: string;
  created_at: string;
  last_used_at: string | null;
}

/** Returned once at creation; `key` is never retrievable again. */
export interface CreatedApiKey extends ApiKeyItem {
  key: string;
}

export interface TargetItem {
  id: string;
  host: string;
  verified: boolean;
  verified_at: string | null;
  dns_record_name: string;
  dns_record_value: string;
  http_url: string;
  http_body: string;
}

export interface CategoryStats {
  total: number;
  executed: number;
  pct: number;
}

export interface FieldStats {
  total: number;
  covered: number;
  pct: number;
}

export interface CoverageReportResult {
  schema_id: string;
  endpoint_pct: number;
  categories: Record<string, CategoryStats>;
  response_codes: Record<string, number>;
  fields: FieldStats;
  generated_at: string;
}

export interface RegressionEndpoint {
  method: string;
  path: string;
}

export interface ModifiedEndpoint {
  method: string;
  path: string;
  parameters_changed: boolean;
  request_schema_changed: boolean;
  response_schema_changed: boolean;
  auth_changed: boolean;
}

export interface RegressionReport {
  base_schema_id: string;
  target_schema_id: string;
  added: RegressionEndpoint[];
  removed: RegressionEndpoint[];
  modified: ModifiedEndpoint[];
}
