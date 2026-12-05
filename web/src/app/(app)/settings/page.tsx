"use client";

import { KeyRoundIcon, LoaderIcon, PlusIcon } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { CopyButton } from "@/components/app/copy-button";
import { PageHeader } from "@/components/app/page-header";
import { ErrorState, TableSkeleton } from "@/components/app/states";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { API_BASE_URL } from "@/lib/api";
import { formatDate, formatRelative } from "@/lib/format";
import { useApiKeys, useCreateApiKey, useRevokeApiKey } from "@/lib/queries";
import type { CreatedApiKey } from "@/lib/types";

export default function SettingsPage() {
  const keys = useApiKeys();
  const create = useCreateApiKey();
  const revoke = useRevokeApiKey();
  const [name, setName] = useState("");
  const [created, setCreated] = useState<CreatedApiKey | null>(null);

  const cliCommand = created
    ? `testbud-cli \\\n  --api-url ${API_BASE_URL} \\\n  --api-key ${created.key} \\\n  --project-id <project-id> --version "$GIT_SHA" \\\n  --schema-file ./openapi.yaml --target-url https://staging.example.com`
    : "";

  return (
    <>
      <PageHeader title="API keys" description="Authenticate the TestBud CLI and CI pipelines. Keys are stored hashed." />

      <Card className="mb-6">
        <CardHeader>
          <CardTitle>Create a key</CardTitle>
          <CardDescription>
            Send it in the <code className="rounded bg-muted px-1 text-xs">X-API-Key</code> header. You can see the
            full key only once.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            className="flex gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              create.mutate(name.trim() || "CLI key", {
                onSuccess: (k) => {
                  setCreated(k);
                  setName("");
                },
                onError: (err) => toast.error(err.message),
              });
            }}
          >
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Key name, e.g. GitHub Actions" maxLength={64} />
            <Button type="submit" disabled={create.isPending}>
              {create.isPending ? <LoaderIcon className="animate-spin" /> : <PlusIcon />}
              Create key
            </Button>
          </form>
        </CardContent>
      </Card>

      <Dialog open={!!created} onOpenChange={(o) => !o && setCreated(null)}>
        <DialogContent className="sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>Copy your new API key</DialogTitle>
            <DialogDescription>Store it in your CI secrets now — it won&apos;t be shown again.</DialogDescription>
          </DialogHeader>
          {created && (
            <div className="flex flex-col gap-4">
              <div className="flex items-center gap-1 rounded-md border bg-muted/40 py-1 pr-1 pl-3">
                <code className="min-w-0 flex-1 truncate text-sm">{created.key}</code>
                <CopyButton value={created.key} label="Copy API key" />
              </div>
              <div>
                <p className="mb-1.5 text-xs font-medium text-muted-foreground">Use it with the CLI</p>
                <div className="relative">
                  <pre className="overflow-x-auto rounded-md border bg-muted/40 p-3 pr-10 text-xs leading-relaxed">{cliCommand}</pre>
                  <div className="absolute top-1.5 right-1.5">
                    <CopyButton value={cliCommand} label="Copy command" />
                  </div>
                </div>
              </div>
            </div>
          )}
          <DialogFooter>
            <Button onClick={() => setCreated(null)}>Done</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {keys.isPending ? (
        <TableSkeleton rows={3} />
      ) : keys.error ? (
        <ErrorState error={keys.error} />
      ) : keys.data.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <KeyRoundIcon />
            </EmptyMedia>
            <EmptyTitle>No API keys</EmptyTitle>
            <EmptyDescription>Create a key to run TestBud from your CI pipeline.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <div className="rounded-lg border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>Key</TableHead>
                <TableHead>Created</TableHead>
                <TableHead>Last used</TableHead>
                <TableHead className="w-24" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {keys.data.map((k) => (
                <TableRow key={k.id}>
                  <TableCell className="font-medium">{k.name}</TableCell>
                  <TableCell>
                    <code className="text-xs text-muted-foreground">{k.prefix}…</code>
                  </TableCell>
                  <TableCell className="text-muted-foreground">{formatDate(k.created_at)}</TableCell>
                  <TableCell className="text-muted-foreground">{formatRelative(k.last_used_at)}</TableCell>
                  <TableCell className="text-right">
                    <AlertDialog>
                      <AlertDialogTrigger asChild>
                        <Button variant="ghost" size="sm" className="text-destructive hover:text-destructive">
                          Revoke
                        </Button>
                      </AlertDialogTrigger>
                      <AlertDialogContent>
                        <AlertDialogHeader>
                          <AlertDialogTitle>Revoke “{k.name}”?</AlertDialogTitle>
                          <AlertDialogDescription>
                            Anything using this key — CI jobs, scripts — will immediately stop authenticating. This
                            cannot be undone.
                          </AlertDialogDescription>
                        </AlertDialogHeader>
                        <AlertDialogFooter>
                          <AlertDialogCancel>Cancel</AlertDialogCancel>
                          <AlertDialogAction
                            onClick={() =>
                              revoke.mutate(k.id, {
                                onSuccess: () => toast.success(`Revoked “${k.name}”`),
                                onError: (err) => toast.error(err.message),
                              })
                            }
                          >
                            Revoke key
                          </AlertDialogAction>
                        </AlertDialogFooter>
                      </AlertDialogContent>
                    </AlertDialog>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
    </>
  );
}
