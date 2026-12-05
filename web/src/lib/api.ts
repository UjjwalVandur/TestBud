import type {
  ApiKeyItem,
  CreatedApiKey,
  Project,
  RunItem,
  TargetItem,
  SchemaListItem,
  SchemaDetailResult,
  UploadSchemaResult,
  ExecutionListResult,
  ExecutionRunResult,
  CoverageReportResult,
  RegressionReport,
  TestCaseDetail,
} from "./types";

const BASE_URL =
  process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

/**
 * Returns the current Clerk session JWT. The dashboard authenticates only with
 * Clerk sessions; API keys are for the CLI and are never stored in the browser.
 * (Phase 3 replaces this global lookup with Clerk's useAuth().getToken().)
 */
async function getToken(): Promise<string> {
  if (typeof window === "undefined") return "";
  // @ts-expect-error window.Clerk is injected by Next.js ClerkProvider
  const token: string | null = (await window.Clerk?.session?.getToken()) ?? null;
  return token ?? "";
}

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

async function request<T>(
  path: string,
  opts: RequestInit = {}
): Promise<T> {
  const token = await getToken();
  const headers: Record<string, string> = {
    ...(opts.headers as Record<string, string>),
  };
  
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }

  const res = await fetch(`${BASE_URL}${path}`, { ...opts, headers });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as {
      error?: string;
      code?: string;
    };
    throw new ApiError(
      body.error ?? `HTTP ${res.status}`,
      res.status,
      body.code ?? "unknown_error"
    );
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

/* ── Health ── */
export async function checkHealth(): Promise<{ status: string }> {
  return request("/health");
}

/* ── Schemas ── */
export async function listSchemas(
  projectId?: string
): Promise<SchemaListItem[]> {
  const q = projectId ? `?project_id=${projectId}` : "";
  return request(`/api/schemas${q}`);
}

export async function getSchemaDetail(
  id: string
): Promise<SchemaDetailResult> {
  return request(`/api/schemas/${id}`);
}

export async function uploadSchema(
  projectId: string,
  version: string,
  file: File
): Promise<UploadSchemaResult> {
  const form = new FormData();
  form.append("project_id", projectId);
  form.append("version", version);
  form.append("file", file);

  return request("/api/schemas", {
    method: "POST",
    body: form,
  });
}

/* ── Executions ── */
export async function triggerExecution(
  schemaId: string,
  targetUrl: string,
  authHeaders?: Record<string, string>,
  altAuthHeaders?: Record<string, string>,
  variables?: Record<string, string>
): Promise<ExecutionRunResult> {
  return request(`/api/schemas/${schemaId}/executions`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      target_url: targetUrl,
      auth_headers: authHeaders,
      alt_auth_headers: altAuthHeaders,
      variables,
    }),
  });
}

export async function listExecutions(
  schemaId: string,
  runId?: string
): Promise<ExecutionListResult> {
  const q = runId ? `?run_id=${encodeURIComponent(runId)}` : "";
  return request(`/api/schemas/${schemaId}/executions${q}`);
}

export async function listRuns(schemaId: string): Promise<RunItem[]> {
  return request(`/api/schemas/${schemaId}/runs`);
}

/* ── Projects ── */
export async function listProjects(): Promise<Project[]> {
  return request("/api/projects");
}

export async function getProject(id: string): Promise<Project> {
  return request(`/api/projects/${id}`);
}

export async function setProjectVariables(
  id: string,
  variables: Record<string, string>
): Promise<Project> {
  return request(`/api/projects/${id}/variables`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ variables }),
  });
}

export async function createProject(name: string): Promise<Project> {
  return request("/api/projects", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name }),
  });
}

/* ── Target verification ── */
export async function listTargets(projectId: string): Promise<TargetItem[]> {
  return request(`/api/projects/${projectId}/targets`);
}

/** Registers a host (or URL) for verification; idempotent per project+host. */
export async function addTarget(
  projectId: string,
  hostOrUrl: string
): Promise<TargetItem> {
  return request(`/api/projects/${projectId}/targets`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ host: hostOrUrl }),
  });
}

export async function verifyTarget(
  projectId: string,
  targetId: string
): Promise<TargetItem> {
  return request(`/api/projects/${projectId}/targets/${targetId}/verify`, {
    method: "POST",
  });
}

/* ── API keys ── */
export async function listApiKeys(): Promise<ApiKeyItem[]> {
  return request("/api/keys");
}

export async function createApiKey(name: string): Promise<CreatedApiKey> {
  return request("/api/keys", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name }),
  });
}

export async function revokeApiKey(id: string): Promise<void> {
  return request(`/api/keys/${id}`, { method: "DELETE" });
}

/* ── Coverage ── */
export async function getCoverage(
  schemaId: string
): Promise<CoverageReportResult> {
  return request(`/api/schemas/${schemaId}/coverage`);
}

/* ── Regression ── */
export async function getRegression(
  schemaId: string
): Promise<RegressionReport> {
  return request(`/api/schemas/${schemaId}/regression`);
}

export async function getTestCasesByEndpoint(
  endpointId: string
): Promise<TestCaseDetail[]> {
  return request(`/api/endpoints/${endpointId}/testcases`);
}
