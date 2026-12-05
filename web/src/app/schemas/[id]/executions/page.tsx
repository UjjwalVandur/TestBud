"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import {
  ApiError,
  addTarget,
  getProject,
  getSchemaDetail,
  listExecutions,
  setProjectVariables,
  triggerExecution,
  verifyTarget,
} from "@/lib/api";
import type { ExecutionListResult, ExecutionRunResult, Project, TargetItem } from "@/lib/types";

/** Parses an optional JSON object of string values entered in a textarea. */
function parseStringMap(label: string, s: string): Record<string, string> | undefined {
  if (!s.trim()) return undefined;
  let parsed: unknown;
  try {
    parsed = JSON.parse(s);
  } catch {
    throw new Error(`${label} must be valid JSON`);
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error(`${label} must be a JSON object`);
  }
  return Object.fromEntries(Object.entries(parsed).map(([k, v]) => [k, String(v)]));
}

export default function ExecutionsPage() {
  const params = useParams();
  const schemaId = params.id as string;
  const [data, setData] = useState<ExecutionListResult | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Trigger form state
  const [showTrigger, setShowTrigger] = useState(false);
  const [targetUrl, setTargetUrl] = useState("");
  const [authHeaders, setAuthHeaders] = useState("");
  const [altAuthHeaders, setAltAuthHeaders] = useState("");
  const [runVariables, setRunVariables] = useState("");
  const [running, setRunning] = useState(false);

  // Project variables: real values (e.g. an existing petId) for generated parameters.
  const [project, setProject] = useState<Project | null>(null);
  const [varsText, setVarsText] = useState("");
  const [savingVars, setSavingVars] = useState(false);
  const [varsMessage, setVarsMessage] = useState("");
  const [runResult, setRunResult] = useState<ExecutionRunResult | null>(null);

  // Target ownership verification (required when the server runs in strict mode).
  const [pendingTarget, setPendingTarget] = useState<{ projectId: string; target: TargetItem } | null>(null);
  const [verifying, setVerifying] = useState(false);
  const [verifyError, setVerifyError] = useState("");

  function refresh(isInitial = false) {
    if (!isInitial) setLoading(true);
    listExecutions(schemaId)
      .then(setData)
      .catch((e: Error) => setError(e.message))
      .finally(() => setLoading(false));
  }

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    refresh(true);
    getSchemaDetail(schemaId)
      .then((schema) => getProject(schema.project_id))
      .then((p) => {
        setProject(p);
        setVarsText(Object.keys(p.variables).length ? JSON.stringify(p.variables, null, 2) : "");
      })
      .catch((e: Error) => setError(e.message));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [schemaId]);

  async function handleSaveVariables() {
    if (!project) return;
    setSavingVars(true);
    setVarsMessage("");
    try {
      const updated = await setProjectVariables(project.id, parseStringMap("Variables", varsText) ?? {});
      setProject(updated);
      setVarsMessage("Saved");
    } catch (ex: unknown) {
      setVarsMessage((ex as Error).message);
    } finally {
      setSavingVars(false);
    }
  }

  async function handleTrigger(e: React.FormEvent) {
    e.preventDefault();
    setRunning(true);
    setError("");
    setRunResult(null);
    try {
      const result = await triggerExecution(
        schemaId,
        targetUrl,
        parseStringMap("Auth headers", authHeaders),
        parseStringMap("Alt auth headers", altAuthHeaders),
        parseStringMap("Run variables", runVariables)
      );
      setRunResult(result);
      setShowTrigger(false);
      setPendingTarget(null);
      refresh();
    } catch (ex: unknown) {
      if (ex instanceof ApiError && ex.code === "target_not_verified") {
        await startVerification();
      } else {
        setError((ex as Error).message);
      }
    } finally {
      setRunning(false);
    }
  }

  // Registers the target host with the schema's project and shows how to prove ownership.
  async function startVerification() {
    try {
      const schema = await getSchemaDetail(schemaId);
      const target = await addTarget(schema.project_id, targetUrl);
      setPendingTarget({ projectId: schema.project_id, target });
      setVerifyError("");
      setShowTrigger(false);
    } catch (ex: unknown) {
      setError((ex as Error).message);
    }
  }

  async function handleVerify() {
    if (!pendingTarget) return;
    setVerifying(true);
    setVerifyError("");
    try {
      const target = await verifyTarget(pendingTarget.projectId, pendingTarget.target.id);
      setPendingTarget({ ...pendingTarget, target });
    } catch (ex: unknown) {
      setVerifyError((ex as Error).message);
    } finally {
      setVerifying(false);
    }
  }

  const summary = data?.summary;
  const passRate =
    summary && summary.total > 0
      ? ((summary.passed / summary.total) * 100).toFixed(1)
      : "0";

  return (
    <div className="animate-slide-up">
      {/* Breadcrumb + header */}
      <div className="mb-8">
        <div className="text-xs text-[var(--text-muted)] mb-2">
          <Link href="/schemas" className="hover:text-[var(--accent-blue)] no-underline">
            Schemas
          </Link>{" "}
          /{" "}
          <Link
            href={`/schemas/${schemaId}`}
            className="hover:text-[var(--accent-blue)] no-underline"
          >
            {schemaId.slice(0, 8)}…
          </Link>{" "}
          / Executions
        </div>
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-bold">Execution History</h1>
          <button onClick={() => setShowTrigger(true)} className="btn-primary">
            ▶ Run Tests
          </button>
        </div>
      </div>

      {error && (
        <div className="mb-6 rounded-xl bg-[var(--accent-rose)]/10 border border-[var(--accent-rose)]/20 px-5 py-4 text-sm text-[var(--accent-rose)]">
          {error}
        </div>
      )}

      {runResult && (
        <div className="mb-6 rounded-xl bg-[var(--accent-emerald)]/10 border border-[var(--accent-emerald)]/20 px-5 py-4 text-sm text-[var(--accent-emerald)]">
          Run {runResult.status}: {runResult.passed} passed, {runResult.failed}{" "}
          failed out of {runResult.total} test cases
          {runResult.skipped > 0 && (
            <> ({runResult.skipped} skipped: add alt auth headers to run cross-user checks)</>
          )}
          .
        </div>
      )}

      {pendingTarget && (
        <div className="glass-card mb-6 p-6">
          {pendingTarget.target.verified ? (
            <div className="flex items-center justify-between gap-4">
              <p className="text-sm text-[var(--accent-emerald)]">
                <strong>{pendingTarget.target.host}</strong> is verified. You can run tests against it now.
              </p>
              <button
                onClick={() => {
                  setPendingTarget(null);
                  setShowTrigger(true);
                }}
                className="btn-primary whitespace-nowrap"
              >
                Run tests
              </button>
            </div>
          ) : (
            <>
              <h2 className="mb-1 text-base font-semibold">
                Verify that you own {pendingTarget.target.host}
              </h2>
              <p className="mb-4 text-sm text-[var(--text-secondary)]">
                TestBud only sends test traffic, including security probes, to hosts your project has proven it
                controls. Use either method below, then click Verify.
              </p>
              <div className="mb-4 grid gap-4 md:grid-cols-2">
                <div className="rounded-lg border border-[var(--border-subtle)] p-4">
                  <p className="mb-2 text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                    Option 1: DNS TXT record
                  </p>
                  <p className="text-xs text-[var(--text-secondary)]">Name</p>
                  <p className="mb-2 break-all font-mono text-xs">{pendingTarget.target.dns_record_name}</p>
                  <p className="text-xs text-[var(--text-secondary)]">Value</p>
                  <p className="break-all font-mono text-xs">{pendingTarget.target.dns_record_value}</p>
                </div>
                <div className="rounded-lg border border-[var(--border-subtle)] p-4">
                  <p className="mb-2 text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                    Option 2: HTTPS file
                  </p>
                  <p className="text-xs text-[var(--text-secondary)]">Serve at</p>
                  <p className="mb-2 break-all font-mono text-xs">{pendingTarget.target.http_url}</p>
                  <p className="text-xs text-[var(--text-secondary)]">With body</p>
                  <p className="break-all font-mono text-xs">{pendingTarget.target.http_body}</p>
                </div>
              </div>
              {verifyError && (
                <p className="mb-3 text-sm text-[var(--accent-rose)]">{verifyError}</p>
              )}
              <div className="flex justify-end gap-3">
                <button onClick={() => setPendingTarget(null)} className="btn-secondary">
                  Cancel
                </button>
                <button onClick={handleVerify} disabled={verifying} className="btn-primary">
                  {verifying ? "Checking…" : "Verify"}
                </button>
              </div>
            </>
          )}
        </div>
      )}

      {/* Trigger modal */}
      {showTrigger && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60 backdrop-blur-sm">
          <div className="glass-card w-full max-w-lg p-8 animate-slide-up">
            <h2 className="text-xl font-bold mb-1">Trigger Test Execution</h2>
            <p className="text-sm text-[var(--text-secondary)] mb-6">
              Run all generated test cases against your target API.
            </p>
            <form onSubmit={handleTrigger} className="flex flex-col gap-4">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">
                  Target URL *
                </label>
                <input
                  required
                  value={targetUrl}
                  onChange={(e) => setTargetUrl(e.target.value)}
                  placeholder="https://your-api.example.com"
                  className="w-full"
                />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">
                  Auth Headers (JSON, optional)
                </label>
                <textarea
                  value={authHeaders}
                  onChange={(e) => setAuthHeaders(e.target.value)}
                  placeholder={'{"Authorization": "Bearer ..."}'}
                  rows={2}
                  className="w-full font-mono text-xs"
                />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">
                  Alt Auth Headers (JSON, optional)
                </label>
                <textarea
                  value={altAuthHeaders}
                  onChange={(e) => setAltAuthHeaders(e.target.value)}
                  placeholder={'{"Authorization": "Bearer alt_user_token"}'}
                  rows={2}
                  className="w-full font-mono text-xs"
                />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-[var(--text-secondary)]">
                  Run Variables (JSON, optional; override project variables)
                </label>
                <textarea
                  value={runVariables}
                  onChange={(e) => setRunVariables(e.target.value)}
                  placeholder={'{"petId": "42"}'}
                  rows={2}
                  className="w-full font-mono text-xs"
                />
              </div>
              <div className="flex justify-end gap-3 mt-2">
                <button
                  type="button"
                  onClick={() => setShowTrigger(false)}
                  className="btn-secondary"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={running}
                  className="btn-primary"
                >
                  {running ? "Running…" : "Execute"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {project && (
        <div className="glass-card mb-8 p-6">
          <div className="mb-2 flex items-center justify-between">
            <h2 className="text-base font-semibold">Project variables · {project.name}</h2>
            <button onClick={handleSaveVariables} disabled={savingVars} className="btn-secondary">
              {savingVars ? "Saving…" : "Save"}
            </button>
          </div>
          <p className="mb-3 text-xs text-[var(--text-secondary)]">
            Values replace generated path, query and header parameters with the same name, so positive tests can
            address resources that exist (e.g. <code>{'{"petId": "42"}'}</code>).
          </p>
          <textarea
            value={varsText}
            onChange={(e) => setVarsText(e.target.value)}
            placeholder={'{"petId": "42"}'}
            rows={3}
            className="w-full font-mono text-xs"
          />
          {varsMessage && <p className="mt-2 text-xs text-[var(--text-muted)]">{varsMessage}</p>}
        </div>
      )}

      {/* Summary cards */}
      {summary && (
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-4 mb-8">
          <div className="glass-card p-4 text-center">
            <p className="text-xs uppercase tracking-wider text-[var(--text-muted)] mb-1 font-medium">
              Total
            </p>
            <p className="text-xl font-bold">{summary.total}</p>
          </div>
          <div className="glass-card p-4 text-center">
            <p className="text-xs uppercase tracking-wider text-[var(--text-muted)] mb-1 font-medium">
              Passed
            </p>
            <p className="text-xl font-bold text-[var(--accent-emerald)]">
              {summary.passed}
            </p>
          </div>
          <div className="glass-card p-4 text-center">
            <p className="text-xs uppercase tracking-wider text-[var(--text-muted)] mb-1 font-medium">
              Failed
            </p>
            <p className="text-xl font-bold text-[var(--accent-rose)]">
              {summary.failed}
            </p>
          </div>
          <div className="glass-card p-4 text-center">
            <p className="text-xs uppercase tracking-wider text-[var(--text-muted)] mb-1 font-medium">
              Avg Response
            </p>
            <p className="text-xl font-bold">
              {summary.avg_response_ms.toFixed(0)}ms
            </p>
          </div>
        </div>
      )}

      {/* Pass rate bar */}
      {summary && summary.total > 0 && (
        <div className="glass-card p-6 mb-8">
          <div className="flex justify-between mb-2">
            <span className="text-sm font-medium">Pass Rate</span>
            <span className="text-sm font-bold">{passRate}%</span>
          </div>
          <div className="progress-bar">
            <div
              className="progress-fill"
              style={{
                width: `${passRate}%`,
                background:
                  Number(passRate) >= 80
                    ? "var(--accent-emerald)"
                    : Number(passRate) >= 50
                    ? "var(--accent-amber)"
                    : "var(--accent-rose)",
              }}
            />
          </div>
        </div>
      )}

      {/* Execution log */}
      {loading ? (
        <div className="flex items-center justify-center py-20 text-[var(--text-muted)]">
          Loading executions…
        </div>
      ) : !data || data.executions.length === 0 ? (
        <div className="glass-card flex flex-col items-center justify-center py-16 text-center">
          <span className="text-4xl mb-4">▶</span>
          <p className="text-[var(--text-secondary)]">
            No executions yet. Click &ldquo;Run Tests&rdquo; to get started.
          </p>
        </div>
      ) : (
        <div className="glass-card overflow-hidden">
          <div className="px-6 py-4 border-b border-[var(--border-subtle)]">
            <h2 className="text-base font-semibold">
              Execution Log ({data.executions.length})
            </h2>
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left text-[var(--text-muted)] text-xs uppercase tracking-wider">
                  <th className="px-6 py-3 font-medium">Status</th>
                  <th className="px-6 py-3 font-medium">Test</th>
                  <th className="px-6 py-3 font-medium">Expected</th>
                  <th className="px-6 py-3 font-medium">Actual</th>
                  <th className="px-6 py-3 font-medium">Response</th>
                  <th className="px-6 py-3 font-medium">Time</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-subtle)]">
                {data.executions.map((ex) => (
                  <tr
                    key={ex.execution_id}
                    className="hover:bg-white/[0.02] transition-colors"
                  >
                    <td className="px-6 py-3">
                      <span
                        className={`inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium ${
                          ex.passed ? "status-pass" : "status-fail"
                        }`}
                      >
                        {ex.passed ? "✓ Pass" : "✗ Fail"}
                      </span>
                    </td>
                    <td className="px-6 py-3">
                      <div className="flex items-center gap-2">
                        <span
                          className={`cat-${ex.category} rounded-md px-2 py-0.5 text-xs font-medium`}
                        >
                          {ex.category}
                        </span>
                        <span className="text-xs">{ex.name}</span>
                      </div>
                      {!ex.passed && ex.failure_reasons.length > 0 && (
                        <ul className="mt-1.5 list-disc pl-5 text-xs text-[var(--accent-rose)]">
                          {ex.failure_reasons.map((r, i) => (
                            <li key={i}>{r}</li>
                          ))}
                        </ul>
                      )}
                      {!ex.passed && ex.response_snippet && (
                        <pre className="mt-1.5 max-w-xl overflow-x-auto rounded bg-black/40 p-2 text-[10px] text-[var(--text-muted)]">
                          {ex.response_snippet}
                        </pre>
                      )}
                    </td>
                    <td className="px-6 py-3 font-mono text-xs whitespace-nowrap">
                      {ex.expected || ex.expected_status}
                    </td>
                    <td className="px-6 py-3 font-mono text-xs">
                      {ex.actual_status}
                    </td>
                    <td className="px-6 py-3 text-[var(--text-secondary)]">
                      {ex.response_ms}ms
                    </td>
                    <td className="px-6 py-3 text-[var(--text-muted)] text-xs">
                      {new Date(ex.ran_at).toLocaleString()}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}
