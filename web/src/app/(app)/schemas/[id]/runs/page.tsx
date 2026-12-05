"use client";

import { PlayIcon } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";

import { PassBar, RunStatusBadge } from "@/components/app/badges";
import { ErrorState, TableSkeleton } from "@/components/app/states";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatDateTime, formatDuration, passRate, pct } from "@/lib/format";
import { useRuns } from "@/lib/queries";
import { isActiveRun } from "@/lib/types";

export default function RunsPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const runs = useRuns(id);

  if (runs.isPending) return <TableSkeleton />;
  if (runs.error) return <ErrorState error={runs.error} />;
  const items = runs.data.pages.flat();
  if (items.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <PlayIcon />
          </EmptyMedia>
          <EmptyTitle>No runs yet</EmptyTitle>
          <EmptyDescription>Use “Run tests” to execute this spec&apos;s test suite against your API.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }

  return (
    <div className="flex flex-col gap-3">
    <div className="rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Status</TableHead>
            <TableHead>Started</TableHead>
            <TableHead>Target</TableHead>
            <TableHead className="w-40">Pass rate</TableHead>
            <TableHead className="text-right">Passed</TableHead>
            <TableHead className="text-right">Failed</TableHead>
            <TableHead className="text-right">Skipped</TableHead>
            <TableHead className="text-right">Duration</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.map((r) => (
            <TableRow
              key={r.run_id}
              className="cursor-pointer"
              onClick={() => router.push(`/schemas/${id}/runs/${r.run_id}`)}
            >
              <TableCell>
                <Link href={`/schemas/${id}/runs/${r.run_id}`} onClick={(e) => e.stopPropagation()}>
                  <RunStatusBadge status={r.status} />
                </Link>
              </TableCell>
              <TableCell className="text-muted-foreground">{formatDateTime(r.queued_at)}</TableCell>
              <TableCell className="max-w-56 truncate font-mono text-xs">{r.target_url}</TableCell>
              <TableCell>
                {isActiveRun(r.status) ? (
                  <div className="flex items-center gap-2">
                    <Progress value={r.planned_total ? ((r.total + r.skipped) / r.planned_total) * 100 : 0} />
                    <span className="w-10 text-right text-xs tabular-nums text-muted-foreground">
                      {r.total + r.skipped}/{r.planned_total}
                    </span>
                  </div>
                ) : (
                  <div className="flex items-center gap-2">
                    <PassBar passed={r.passed} failed={r.failed} />
                    <span className="w-10 text-right text-xs tabular-nums">{pct(passRate(r.passed, r.total))}</span>
                  </div>
                )}
              </TableCell>
              <TableCell className="text-right tabular-nums text-success">{r.passed}</TableCell>
              <TableCell className="text-right tabular-nums text-destructive">{r.failed}</TableCell>
              <TableCell className="text-right tabular-nums text-muted-foreground">{r.skipped}</TableCell>
              <TableCell className="text-right text-muted-foreground">{formatDuration(r.started_at, r.finished_at)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
      {runs.hasNextPage && (
        <Button variant="outline" className="self-center" onClick={() => runs.fetchNextPage()} disabled={runs.isFetchingNextPage}>
          {runs.isFetchingNextPage ? "Loading…" : "Load older runs"}
        </Button>
      )}
    </div>
  );
}
