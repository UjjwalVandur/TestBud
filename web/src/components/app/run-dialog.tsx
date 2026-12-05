"use client";

import { LoaderIcon, PlayIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { KeyValueEditor, toMap, type KVRow } from "@/components/app/key-value-editor";
import { TargetVerification } from "@/components/app/target-verification";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ApiError } from "@/lib/api";
import { useApi, useStartRun } from "@/lib/queries";
import type { TargetItem } from "@/lib/types";

export function RunDialog({ schemaId, projectId }: { schemaId: string; projectId: string }) {
  const router = useRouter();
  const api = useApi();
  const start = useStartRun(schemaId);

  const [open, setOpen] = useState(false);
  const [targetUrl, setTargetUrl] = useState("");
  const [auth, setAuth] = useState<KVRow[]>([{ key: "Authorization", value: "" }]);
  const [altAuth, setAltAuth] = useState<KVRow[]>([]);
  const [vars, setVars] = useState<KVRow[]>([]);
  const [pendingTarget, setPendingTarget] = useState<TargetItem | null>(null);

  function submit(e?: React.FormEvent) {
    e?.preventDefault();
    start.mutate(
      {
        targetUrl,
        authHeaders: toMap(auth.filter((r) => r.value)),
        altAuthHeaders: toMap(altAuth.filter((r) => r.value)),
        variables: toMap(vars),
      },
      {
        onSuccess: (res) => {
          const extra = res.skipped ? ` · ${res.skipped} skipped` : "";
          toast.success(`Run ${res.status}: ${res.passed}/${res.total} passed${extra}`);
          setOpen(false);
          setPendingTarget(null);
          router.push(`/schemas/${schemaId}/runs/${res.run_id}`);
        },
        onError: async (err) => {
          if (err instanceof ApiError && err.code === "target_not_verified") {
            try {
              setPendingTarget(await api.addTarget(projectId, targetUrl));
            } catch (inner) {
              toast.error((inner as Error).message);
            }
            return;
          }
          toast.error(err.message);
        },
      }
    );
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (!o) setPendingTarget(null);
      }}
    >
      <DialogTrigger asChild>
        <Button>
          <PlayIcon /> Run tests
        </Button>
      </DialogTrigger>
      <DialogContent className="max-h-[90svh] overflow-y-auto sm:max-w-2xl">
        {pendingTarget ? (
          <div className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Verify your API host first</DialogTitle>
              <DialogDescription>
                Runs can only target hosts this project has verified. You only need to do this once per host.
              </DialogDescription>
            </DialogHeader>
            <TargetVerification projectId={projectId} target={pendingTarget} onVerified={setPendingTarget} />
            <DialogFooter>
              <Button variant="outline" onClick={() => setPendingTarget(null)}>
                Back
              </Button>
              <Button onClick={() => submit()} disabled={!pendingTarget.verified || start.isPending}>
                {start.isPending && <LoaderIcon className="animate-spin" />}
                Run tests
              </Button>
            </DialogFooter>
          </div>
        ) : (
          <form onSubmit={submit} className="flex flex-col gap-5">
            <DialogHeader>
              <DialogTitle>Run tests</DialogTitle>
              <DialogDescription>
                Executes every generated test case against your API. Credentials are sent with this run only and
                are never stored.
              </DialogDescription>
            </DialogHeader>

            <div className="flex flex-col gap-2">
              <Label htmlFor="target-url">Target base URL</Label>
              <Input
                id="target-url"
                type="url"
                value={targetUrl}
                onChange={(e) => setTargetUrl(e.target.value)}
                placeholder="https://staging-api.example.com"
                required
              />
            </div>

            <div className="flex flex-col gap-2">
              <Label>Auth headers</Label>
              <p className="text-xs text-muted-foreground">Sent with every request except the no-credentials probes.</p>
              <KeyValueEditor rows={auth} onChange={setAuth} keyPlaceholder="Header" valuePlaceholder="Value" addLabel="Add header" secret />
            </div>

            <div className="flex flex-col gap-2">
              <Label>Second user&apos;s auth headers (optional)</Label>
              <p className="text-xs text-muted-foreground">
                Enables cross-user checks: a valid user must not access another user&apos;s resources.
              </p>
              <KeyValueEditor rows={altAuth} onChange={setAltAuth} keyPlaceholder="Header" valuePlaceholder="Value" addLabel="Add header" secret />
            </div>

            <div className="flex flex-col gap-2">
              <Label>Run variables (optional)</Label>
              <p className="text-xs text-muted-foreground">Override project variables for this run, e.g. petId = 42.</p>
              <KeyValueEditor rows={vars} onChange={setVars} keyPlaceholder="Parameter" valuePlaceholder="Value" addLabel="Add variable" />
            </div>

            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={start.isPending || !targetUrl}>
                {start.isPending ? <LoaderIcon className="animate-spin" /> : <PlayIcon />}
                {start.isPending ? "Running…" : "Start run"}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
