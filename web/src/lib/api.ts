import type {
  ApiKeyItem,
  CoverageReportResult,
  CreatedApiKey,
  ExecutionListResult,
  Project,
  RegressionReport,
  RunItem,
  SchemaDetailResult,
  SchemaListItem,
  TargetItem,
  TestCaseDetail,
  UploadSchemaResult,
} from "./types";

export const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

/** Error thrown for non-2xx API responses. `code` is the backend's stable error code. */
export class ApiError extends Error {
  constructor(
    message: string,
    public readonly status: number,
    public readonly code: string
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export type TokenGetter = () => Promise<string | null>;

export interface RunRequest {
  targetUrl: string;
  authHeaders?: Record<string, string>;
  altAuthHeaders?: Record<string, string>;
  variables?: Record<string, string>;
}

/**
 * Creates a typed client for the TestBud API. The dashboard authenticates with
 * the Clerk session token only; API keys are for the CLI and never stored in
 * the browser.
 */
export function createApiClient(getToken: TokenGetter) {
  async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
    const token = await getToken();
    const headers = new Headers(init.headers);
    if (token) headers.set("Authorization", `Bearer ${token}`);

    const res = await fetch(`${API_BASE_URL}${path}`, { ...init, headers });
    if (!res.ok) {
      const body = (await res.json().catch(() => ({}))) as { error?: string; code?: string };
      throw new ApiError(body.error ?? `Request failed (HTTP ${res.status})`, res.status, body.code ?? "unknown_error");
    }
    if (res.status === 204) return undefined as T;
    return (await res.json()) as T;
  }

  const json = (method: string, body: unknown): RequestInit => ({
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });

  return {
    /* Projects */
    listProjects: () => request<Project[]>("/api/projects"),
    getProject: (id: string) => request<Project>(`/api/projects/${id}`),
    createProject: (name: string) => request<Project>("/api/projects", json("POST", { name })),
    setProjectVariables: (id: string, variables: Record<string, string>) =>
      request<Project>(`/api/projects/${id}/variables`, json("PUT", { variables })),

    /* Target verification */
    listTargets: (projectId: string) => request<TargetItem[]>(`/api/projects/${projectId}/targets`),
    addTarget: (projectId: string, hostOrUrl: string) =>
      request<TargetItem>(`/api/projects/${projectId}/targets`, json("POST", { host: hostOrUrl })),
    verifyTarget: (projectId: string, targetId: string) =>
      request<TargetItem>(`/api/projects/${projectId}/targets/${targetId}/verify`, { method: "POST" }),

    /* Schemas */
    listSchemas: (projectId?: string) =>
      request<SchemaListItem[]>(`/api/schemas${projectId ? `?project_id=${encodeURIComponent(projectId)}` : ""}`),
    getSchema: (id: string) => request<SchemaDetailResult>(`/api/schemas/${id}`),
    uploadSchema: (projectId: string, version: string, file: File) => {
      const form = new FormData();
      form.append("project_id", projectId);
      form.append("version", version);
      form.append("file", file);
      return request<UploadSchemaResult>("/api/schemas", { method: "POST", body: form });
    },
    getTestCases: (endpointId: string) => request<TestCaseDetail[]>(`/api/endpoints/${endpointId}/testcases`),

    /* Runs */
    listRuns: (schemaId: string, opts: { before?: string; limit?: number } = {}) => {
      const q = new URLSearchParams();
      if (opts.before) q.set("before", opts.before);
      if (opts.limit) q.set("limit", String(opts.limit));
      const qs = q.toString();
      return request<RunItem[]>(`/api/schemas/${schemaId}/runs${qs ? `?${qs}` : ""}`);
    },
    getRun: (runId: string) => request<RunItem>(`/api/runs/${runId}`),
    cancelRun: (runId: string) => request<RunItem>(`/api/runs/${runId}/cancel`, { method: "POST" }),
    listExecutions: (schemaId: string, runId?: string) =>
      request<ExecutionListResult>(
        `/api/schemas/${schemaId}/executions${runId ? `?run_id=${encodeURIComponent(runId)}` : ""}`
      ),
    /** Queues a run and returns immediately; poll getRun for progress. */
    startRun: (schemaId: string, run: RunRequest) =>
      request<RunItem>(
        `/api/schemas/${schemaId}/runs`,
        json("POST", {
          target_url: run.targetUrl,
          auth_headers: run.authHeaders,
          alt_auth_headers: run.altAuthHeaders,
          variables: run.variables,
        })
      ),

    /* Analytics */
    getCoverage: (schemaId: string) => request<CoverageReportResult>(`/api/schemas/${schemaId}/coverage`),
    getRegression: (schemaId: string) => request<RegressionReport>(`/api/schemas/${schemaId}/regression`),

    /* API keys */
    listApiKeys: () => request<ApiKeyItem[]>("/api/keys"),
    createApiKey: (name: string) => request<CreatedApiKey>("/api/keys", json("POST", { name })),
    revokeApiKey: (id: string) => request<void>(`/api/keys/${id}`, { method: "DELETE" }),
  };
}

export type ApiClient = ReturnType<typeof createApiClient>;
