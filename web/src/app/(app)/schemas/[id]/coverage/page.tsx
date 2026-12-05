"use client";

import { useParams } from "next/navigation";

import { CategoryBadge } from "@/components/app/badges";
import { ErrorState, StatCard, TableSkeleton } from "@/components/app/states";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { formatDateTime, pct } from "@/lib/format";
import { useCoverage } from "@/lib/queries";
import { cn } from "@/lib/utils";

function statusClass(code: number): string {
  if (code >= 500) return "bg-destructive";
  if (code >= 400) return "bg-warning";
  if (code >= 300) return "bg-chart-5";
  if (code >= 200) return "bg-success";
  return "bg-muted-foreground";
}

export default function CoveragePage() {
  const { id } = useParams<{ id: string }>();
  const coverage = useCoverage(id);

  if (coverage.isPending) return <TableSkeleton />;
  if (coverage.error) return <ErrorState error={coverage.error} />;

  const r = coverage.data;
  const codes = Object.entries(r.response_codes)
    .map(([code, count]) => ({ code: Number(code), count }))
    .sort((a, b) => a.code - b.code);
  const maxCount = Math.max(1, ...codes.map((c) => c.count));

  return (
    <div className="flex flex-col gap-6">
      <p className="text-xs text-muted-foreground">
        Based on every run of this spec version · computed {formatDateTime(r.generated_at)}
      </p>
      <div className="grid gap-4 sm:grid-cols-2">
        <StatCard label="Endpoints exercised" value={pct(r.endpoint_pct)} hint={<Progress value={r.endpoint_pct} className="mt-2" />} />
        <StatCard
          label="Request fields covered"
          value={pct(r.fields.pct)}
          hint={`${r.fields.covered} of ${r.fields.total} fields defined in the spec appear in generated requests`}
        />
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Test categories</CardTitle>
            <CardDescription>Share of generated tests that have been executed.</CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-4">
            {Object.entries(r.categories).map(([name, s]) => (
              <div key={name} className="flex flex-col gap-1.5">
                <div className="flex items-center justify-between text-sm">
                  <CategoryBadge category={name} />
                  <span className="tabular-nums text-muted-foreground">
                    {s.executed}/{s.total} · {pct(s.pct)}
                  </span>
                </div>
                <Progress value={s.pct} />
              </div>
            ))}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Response codes</CardTitle>
            <CardDescription>Status codes your API returned across runs.</CardDescription>
          </CardHeader>
          <CardContent>
            {codes.length === 0 ? (
              <p className="py-6 text-center text-sm text-muted-foreground">Run the tests to see response codes.</p>
            ) : (
              <ul className="flex flex-col gap-2">
                {codes.map(({ code, count }) => (
                  <li key={code} className="grid grid-cols-[3rem_1fr_3rem] items-center gap-3 text-sm">
                    <code className="font-semibold">{code === 0 ? "ERR" : code}</code>
                    <div className="h-2 overflow-hidden rounded-full bg-muted">
                      <div className={cn("h-full rounded-full", statusClass(code))} style={{ width: `${(count / maxCount) * 100}%` }} />
                    </div>
                    <span className="text-right tabular-nums text-muted-foreground">{count}</span>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
