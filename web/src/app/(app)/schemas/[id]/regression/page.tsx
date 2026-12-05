"use client";

import { GitCompareIcon, MinusIcon, PencilIcon, PlusIcon } from "lucide-react";
import { useParams } from "next/navigation";

import { MethodBadge } from "@/components/app/badges";
import { ErrorState, StatCard, TableSkeleton } from "@/components/app/states";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { useRegression } from "@/lib/queries";
import type { ModifiedEndpoint } from "@/lib/types";

const NIL_UUID = "00000000-0000-0000-0000-000000000000";

function changes(m: ModifiedEndpoint): string[] {
  return [
    m.parameters_changed && "parameters",
    m.request_schema_changed && "request body",
    m.response_schema_changed && "responses",
    m.auth_changed && "authentication",
  ].filter(Boolean) as string[];
}

export default function RegressionPage() {
  const { id } = useParams<{ id: string }>();
  const report = useRegression(id);

  if (report.isPending) return <TableSkeleton />;
  if (report.error) return <ErrorState error={report.error} />;
  const r = report.data;

  if (r.base_schema_id === NIL_UUID) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <GitCompareIcon />
          </EmptyMedia>
          <EmptyTitle>First version of this API</EmptyTitle>
          <EmptyDescription>
            Upload a newer spec version to the same project to see added, removed and changed endpoints.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }

  const total = r.added.length + r.removed.length + r.modified.length;
  return (
    <div className="flex flex-col gap-6">
      <p className="text-sm text-muted-foreground">Compared with the previous version uploaded to this project.</p>
      <div className="grid gap-4 sm:grid-cols-3">
        <StatCard label="Added" value={<span className="text-success">{r.added.length}</span>} />
        <StatCard label="Removed" value={<span className="text-destructive">{r.removed.length}</span>} />
        <StatCard label="Changed" value={<span className="text-warning">{r.modified.length}</span>} />
      </div>
      {total === 0 ? (
        <p className="rounded-lg border py-10 text-center text-sm text-muted-foreground">No endpoint changes between these versions.</p>
      ) : (
        <Card>
          <CardHeader>
            <CardTitle>Endpoint changes</CardTitle>
          </CardHeader>
          <CardContent>
            <ul className="divide-y">
              {r.removed.map((e) => (
                <li key={`r-${e.method}-${e.path}`} className="flex items-center gap-3 py-2.5">
                  <MinusIcon className="size-4 text-destructive" />
                  <MethodBadge method={e.method} />
                  <code className="text-sm line-through decoration-destructive/60">{e.path}</code>
                  <span className="ml-auto text-xs text-destructive">removed · breaking for clients</span>
                </li>
              ))}
              {r.modified.map((e) => (
                <li key={`m-${e.method}-${e.path}`} className="flex flex-wrap items-center gap-3 py-2.5">
                  <PencilIcon className="size-4 text-warning" />
                  <MethodBadge method={e.method} />
                  <code className="text-sm">{e.path}</code>
                  <span className="ml-auto text-xs text-muted-foreground">changed: {changes(e).join(", ")}</span>
                </li>
              ))}
              {r.added.map((e) => (
                <li key={`a-${e.method}-${e.path}`} className="flex items-center gap-3 py-2.5">
                  <PlusIcon className="size-4 text-success" />
                  <MethodBadge method={e.method} />
                  <code className="text-sm">{e.path}</code>
                  <span className="ml-auto text-xs text-success">added</span>
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
