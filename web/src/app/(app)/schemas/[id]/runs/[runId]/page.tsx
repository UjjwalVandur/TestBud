"use client";

import { AlertTriangleIcon, ChevronRightIcon } from "lucide-react";
import { useParams } from "next/navigation";
import { useMemo, useState } from "react";

import { CategoryBadge, PassBar, ResultBadge, RunStatusBadge } from "@/components/app/badges";
import { ErrorState, StatCard, TableSkeleton } from "@/components/app/states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { formatDateTime, formatDuration, passRate, pct } from "@/lib/format";
import { useExecutions, useRuns } from "@/lib/queries";
import type { ExecutionItem } from "@/lib/types";
import { cn } from "@/lib/utils";

type ResultFilter = "all" | "failed" | "passed";
const CATEGORIES = ["all", "positive", "negative", "boundary", "security"] as const;

export default function RunDetailPage() {
  const { id, runId } = useParams<{ id: string; runId: string }>();
  const runs = useRuns(id);
  const executions = useExecutions(id, runId);
  const run = runs.data?.find((r) => r.run_id === runId);

  const [result, setResult] = useState<ResultFilter>("failed");
  const [category, setCategory] = useState<(typeof CATEGORIES)[number]>("all");

  const rows = useMemo(() => {
    const all = executions.data?.executions ?? [];
    return all
      .filter((e) => (result === "all" ? true : result === "failed" ? !e.passed : e.passed))
      .filter((e) => category === "all" || e.category === category)
      .sort((a, b) => Number(a.passed) - Number(b.passed) || a.category.localeCompare(b.category) || a.name.localeCompare(b.name));
  }, [executions.data, result, category]);

  if (runs.isPending || executions.isPending) return <TableSkeleton />;
  if (runs.error) return <ErrorState error={runs.error} />;
  if (executions.error) return <ErrorState error={executions.error} />;
  if (!run) return <ErrorState error="This run no longer exists (runs are kept for 90 days)." title="Run not found" />;

  const summary = executions.data.summary;
  const failedCount = executions.data.executions.filter((e) => !e.passed).length;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <RunStatusBadge status={run.status} />
        <span className="text-muted-foreground">{formatDateTime(run.started_at)}</span>
        <span className="text-muted-foreground">·</span>
        <code className="text-xs">{run.target_url}</code>
        <span className="text-muted-foreground">·</span>
        <span className="text-muted-foreground">{formatDuration(run.started_at, run.finished_at)}</span>
      </div>

      {run.error && (
        <Alert variant="destructive">
          <AlertTriangleIcon />
          <AlertTitle>Run did not complete</AlertTitle>
          <AlertDescription>{run.error}</AlertDescription>
        </Alert>
      )}

      <div className="grid gap-4 sm:grid-cols-4">
        <StatCard label="Pass rate" value={pct(passRate(run.passed, run.total))} hint={<PassBar passed={run.passed} failed={run.failed} className="mt-2" />} />
        <StatCard label="Passed" value={<span className="text-success">{run.passed}</span>} />
        <StatCard label="Failed" value={<span className="text-destructive">{run.failed}</span>} />
        <StatCard
          label="Skipped"
          value={run.skipped}
          hint={run.skipped > 0 ? "Add a second user's auth headers to run cross-user checks." : `Avg response ${summary.avg_response_ms.toFixed(0)} ms`}
        />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap gap-1 rounded-lg bg-muted p-1">
          {(["failed", "passed", "all"] as const).map((f) => (
            <Button key={f} size="sm" variant={result === f ? "outline" : "ghost"} onClick={() => setResult(f)} aria-pressed={result === f}>
              {f === "failed" ? `Failed (${failedCount})` : f === "passed" ? "Passed" : "All results"}
            </Button>
          ))}
        </div>
        <div className="flex flex-wrap gap-1">
          {CATEGORIES.map((c) => (
            <Button key={c} size="sm" variant={category === c ? "secondary" : "ghost"} onClick={() => setCategory(c)} aria-pressed={category === c}>
              {c === "all" ? "All categories" : c[0].toUpperCase() + c.slice(1)}
            </Button>
          ))}
        </div>
      </div>

      {rows.length === 0 ? (
        <p className="rounded-lg border py-10 text-center text-sm text-muted-foreground">
          {result === "failed" ? "No failures in this view." : "No test cases match these filters."}
        </p>
      ) : (
        <ul className="divide-y overflow-hidden rounded-lg border">
          {rows.map((e) => (
            <ExecutionRow key={e.execution_id} e={e} />
          ))}
        </ul>
      )}
    </div>
  );
}

function ExecutionRow({ e }: { e: ExecutionItem }) {
  const [open, setOpen] = useState(!e.passed);
  const hasDetails = !e.passed && (e.failure_reasons.length > 0 || !!e.response_snippet);

  return (
    <li>
      <button
        type="button"
        onClick={() => hasDetails && setOpen((o) => !o)}
        className={cn("flex w-full flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 text-left", hasDetails && "hover:bg-muted/40")}
      >
        <ChevronRightIcon
          className={cn("size-4 shrink-0 text-muted-foreground transition-transform", open && "rotate-90", !hasDetails && "invisible")}
        />
        <span className="w-12">
          <ResultBadge passed={e.passed} />
        </span>
        <CategoryBadge category={e.category} />
        <span className="min-w-0 flex-1 text-sm">{e.name || e.rule_id || "Test case"}</span>
        <span className="text-xs text-muted-foreground tabular-nums">
          expected <code className="text-foreground">{e.expected || e.expected_status}</code> · got{" "}
          <code className={cn("font-semibold", e.passed ? "text-success" : "text-destructive")}>{e.actual_status || "—"}</code>
          {" · "}
          {e.response_ms} ms
        </span>
      </button>
      {open && hasDetails && (
        <div className="flex flex-col gap-2 border-t bg-muted/20 px-4 py-3 pl-11">
          {e.failure_reasons.length > 0 && (
            <ul className="flex list-disc flex-col gap-1 pl-4 text-sm text-destructive">
              {e.failure_reasons.map((r, i) => (
                <li key={i}>{r}</li>
              ))}
            </ul>
          )}
          {e.response_snippet && (
            <pre className="max-h-48 overflow-auto rounded-md border bg-background p-2 text-xs">{e.response_snippet}</pre>
          )}
        </div>
      )}
    </li>
  );
}
