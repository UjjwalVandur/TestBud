"use client";

import { ChevronRightIcon, LockIcon } from "lucide-react";
import { useParams } from "next/navigation";
import { useState } from "react";

import { CategoryBadge, MethodBadge } from "@/components/app/badges";
import { ErrorState, TableSkeleton } from "@/components/app/states";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useSchema, useTestCases } from "@/lib/queries";
import type { EndpointDetail, TestCaseDetail } from "@/lib/types";
import { cn } from "@/lib/utils";

const CATEGORIES = ["positive", "negative", "boundary", "security"] as const;

// Execution-only flags are noise in a payload preview.
const HIDDEN_PAYLOAD_KEYS = new Set([
  "description",
  "use_variables",
  "pinned_params",
  "omit_auth",
  "use_other_user_auth",
  "is_rate_limit_probe",
  "rate_limit_probes",
  "is_oversized_probe",
  "oversized_bytes",
]);

export default function SchemaEndpointsPage() {
  const { id } = useParams<{ id: string }>();
  const schema = useSchema(id);
  if (schema.isPending) return <TableSkeleton />;
  if (schema.error) return <ErrorState error={schema.error} />;

  return (
    <div className="overflow-hidden rounded-lg border">
      <div className="hidden grid-cols-[1fr_repeat(4,4.5rem)_4rem] gap-2 border-b bg-muted/40 px-4 py-2 text-xs font-medium text-muted-foreground md:grid">
        <span>Endpoint</span>
        {CATEGORIES.map((c) => (
          <span key={c} className="text-right capitalize">
            {c}
          </span>
        ))}
        <span className="text-right">Total</span>
      </div>
      <div className="divide-y">
        {schema.data.endpoints.map((ep) => (
          <EndpointRow key={ep.endpoint_id} ep={ep} />
        ))}
      </div>
    </div>
  );
}

function EndpointRow({ ep }: { ep: EndpointDetail }) {
  const [open, setOpen] = useState(false);
  const cases = useTestCases(ep.endpoint_id, open);

  return (
    <Collapsible open={open} onOpenChange={setOpen}>
      <CollapsibleTrigger className="grid w-full grid-cols-[1fr_auto] items-center gap-2 px-4 py-3 text-left transition-colors hover:bg-muted/40 md:grid-cols-[1fr_repeat(4,4.5rem)_4rem]">
        <span className="flex min-w-0 items-center gap-3">
          <ChevronRightIcon className={cn("size-4 shrink-0 text-muted-foreground transition-transform", open && "rotate-90")} />
          <MethodBadge method={ep.method} />
          <code className="truncate text-sm">{ep.path}</code>
          {ep.auth_required && (
            <Tooltip>
              <TooltipTrigger asChild>
                <LockIcon className="size-3.5 shrink-0 text-muted-foreground" />
              </TooltipTrigger>
              <TooltipContent>Requires authentication</TooltipContent>
            </Tooltip>
          )}
        </span>
        {CATEGORIES.map((c) => (
          <span key={c} className="hidden text-right text-sm tabular-nums text-muted-foreground md:block">
            {ep.test_counts[c] ?? 0}
          </span>
        ))}
        <span className="text-right text-sm font-medium tabular-nums">{ep.total_tests}</span>
      </CollapsibleTrigger>
      <CollapsibleContent>
        <div className="border-t bg-muted/20 px-4 py-3">
          {cases.isPending ? (
            <TableSkeleton rows={3} />
          ) : cases.error ? (
            <ErrorState error={cases.error} />
          ) : (
            <ul className="flex flex-col gap-2">
              {cases.data.map((tc) => (
                <TestCaseItem key={tc.id} tc={tc} />
              ))}
            </ul>
          )}
        </div>
      </CollapsibleContent>
    </Collapsible>
  );
}

function TestCaseItem({ tc }: { tc: TestCaseDetail }) {
  const [show, setShow] = useState(false);
  const payload = Object.fromEntries(
    Object.entries(tc.payload_json ?? {}).filter(([k]) => !HIDDEN_PAYLOAD_KEYS.has(k))
  );
  const name = tc.name || String(tc.payload_json?.description ?? "Test case");

  return (
    <li className="rounded-md border bg-background">
      <button
        type="button"
        onClick={() => setShow((s) => !s)}
        className="flex w-full flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-left"
      >
        <CategoryBadge category={tc.category} />
        <span className="min-w-0 flex-1 text-sm">{name}</span>
        {tc.rule_id && <code className="text-[11px] text-muted-foreground">{tc.rule_id}</code>}
        <span className="text-xs text-muted-foreground">
          expects <code className="font-semibold text-foreground">{tc.expected || tc.expected_status}</code>
          {tc.validates_body && " + schema"}
        </span>
      </button>
      {show && (
        <pre className="overflow-x-auto border-t bg-muted/30 p-3 text-xs leading-relaxed">
          {JSON.stringify(payload, null, 2)}
        </pre>
      )}
    </li>
  );
}
