"use client";

import { CheckCircle2Icon, GlobeIcon, LoaderIcon } from "lucide-react";
import { toast } from "sonner";

import { CopyButton } from "@/components/app/copy-button";
import { Button } from "@/components/ui/button";
import type { TargetItem } from "@/lib/types";
import { useVerifyTarget } from "@/lib/queries";

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <p className="text-xs text-muted-foreground">{label}</p>
      <div className="mt-0.5 flex items-center gap-1 rounded-md border bg-muted/40 py-0.5 pr-0.5 pl-2">
        <code className="min-w-0 flex-1 truncate text-xs">{value}</code>
        <CopyButton value={value} label={`Copy ${label.toLowerCase()}`} />
      </div>
    </div>
  );
}

/** Shows how to prove ownership of a target host, with a Verify action. */
export function TargetVerification({
  projectId,
  target,
  onVerified,
}: {
  projectId: string;
  target: TargetItem;
  onVerified?: (t: TargetItem) => void;
}) {
  const verify = useVerifyTarget(projectId);

  if (target.verified) {
    return (
      <div className="flex items-center gap-2 text-sm">
        <CheckCircle2Icon className="size-4 text-success" />
        <span className="font-medium">{target.host}</span>
        <span className="text-muted-foreground">is verified</span>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-2">
        <GlobeIcon className="size-4 text-muted-foreground" />
        <span className="font-medium">{target.host}</span>
        <span className="text-xs text-muted-foreground">· not verified</span>
      </div>
      <p className="text-sm text-muted-foreground">
        TestBud only sends test traffic, including security probes, to hosts you prove you control. Publish
        either proof, then verify.
      </p>
      <div className="grid gap-4 md:grid-cols-2">
        <div className="flex flex-col gap-2 rounded-lg border p-3">
          <p className="text-xs font-medium">Option 1 · DNS TXT record</p>
          <Field label="Name" value={target.dns_record_name} />
          <Field label="Value" value={target.dns_record_value} />
        </div>
        <div className="flex flex-col gap-2 rounded-lg border p-3">
          <p className="text-xs font-medium">Option 2 · HTTPS file</p>
          <Field label="URL" value={target.http_url} />
          <Field label="Body" value={target.http_body} />
        </div>
      </div>
      <div className="flex justify-end">
        <Button
          onClick={() =>
            verify.mutate(target.id, {
              onSuccess: (t) => {
                toast.success(`${t.host} verified`);
                onVerified?.(t);
              },
              onError: (e) => toast.error(e.message),
            })
          }
          disabled={verify.isPending}
        >
          {verify.isPending && <LoaderIcon className="animate-spin" />}
          Verify ownership
        </Button>
      </div>
    </div>
  );
}
