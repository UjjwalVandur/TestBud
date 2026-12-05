"use client";

import { ArrowRightIcon, CheckCircle2Icon, CircleIcon, UploadIcon } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { PageHeader } from "@/components/app/page-header";
import { ErrorState, StatCard, TableSkeleton } from "@/components/app/states";
import { UploadSchemaDialog } from "@/components/app/upload-schema-dialog";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatRelative } from "@/lib/format";
import { useApiKeys, useProjects, useSchemas } from "@/lib/queries";
import { cn } from "@/lib/utils";

export default function DashboardPage() {
  const projects = useProjects();
  const schemas = useSchemas();
  const keys = useApiKeys();
  const [uploadOpen, setUploadOpen] = useState(false);

  const projectName = (id: string) => projects.data?.find((p) => p.id === id)?.name ?? "—";
  const endpointTotal = schemas.data?.reduce((n, s) => n + s.endpoint_count, 0) ?? 0;

  const steps = [
    { done: (projects.data?.length ?? 0) > 0, title: "Create a project", body: "Group the versions of one API.", href: "/projects?new=1" },
    { done: (schemas.data?.length ?? 0) > 0, title: "Upload your OpenAPI spec", body: "Tests are generated instantly.", action: () => setUploadOpen(true) },
    { done: false, title: "Run the tests against your API", body: "Verify your host once, then run from any spec version.", href: schemas.data?.[0] ? `/schemas/${schemas.data[0].schema_id}` : undefined },
    { done: (keys.data?.length ?? 0) > 0, title: "Add TestBud to CI", body: "Create an API key for the CLI.", href: "/settings" },
  ];
  const showOnboarding = !schemas.isPending && (schemas.data?.length ?? 0) === 0;

  return (
    <>
      <PageHeader
        title="Dashboard"
        description="Your API specs, generated test suites and recent activity."
        actions={
          <Button onClick={() => setUploadOpen(true)}>
            <UploadIcon /> Upload spec
          </Button>
        }
      />
      <UploadSchemaDialog open={uploadOpen} onOpenChange={setUploadOpen} />

      {showOnboarding && (
        <Card className="mb-6">
          <CardHeader>
            <CardTitle>Get started</CardTitle>
            <CardDescription>From spec to a running test suite in a few minutes.</CardDescription>
          </CardHeader>
          <CardContent>
            <ol className="grid gap-3 md:grid-cols-2">
              {steps.map((s, i) => {
                const content = (
                  <div className={cn("flex h-full gap-3 rounded-lg border p-3 transition-colors", !s.done && "hover:bg-muted/50")}>
                    {s.done ? (
                      <CheckCircle2Icon className="mt-0.5 size-4 shrink-0 text-success" />
                    ) : (
                      <CircleIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                    )}
                    <div>
                      <p className={cn("text-sm font-medium", s.done && "text-muted-foreground line-through")}>
                        {i + 1}. {s.title}
                      </p>
                      <p className="text-xs text-muted-foreground">{s.body}</p>
                    </div>
                  </div>
                );
                return (
                  <li key={s.title}>
                    {s.action && !s.done ? (
                      <button type="button" onClick={s.action} className="h-full w-full text-left">
                        {content}
                      </button>
                    ) : s.href && !s.done ? (
                      <Link href={s.href}>{content}</Link>
                    ) : (
                      content
                    )}
                  </li>
                );
              })}
            </ol>
          </CardContent>
        </Card>
      )}

      <div className="mb-6 grid gap-4 sm:grid-cols-3">
        <StatCard label="Projects" value={projects.data?.length ?? "—"} />
        <StatCard label="Spec versions" value={schemas.data?.length ?? "—"} />
        <StatCard label="Endpoints under test" value={schemas.data ? endpointTotal : "—"} />
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Recent specs</CardTitle>
          <CardDescription>The latest spec versions across your projects.</CardDescription>
        </CardHeader>
        <CardContent>
          {schemas.isPending ? (
            <TableSkeleton rows={4} />
          ) : schemas.error ? (
            <ErrorState error={schemas.error} />
          ) : schemas.data.length === 0 ? (
            <p className="py-6 text-center text-sm text-muted-foreground">No specs uploaded yet.</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Version</TableHead>
                  <TableHead>Project</TableHead>
                  <TableHead className="text-right">Endpoints</TableHead>
                  <TableHead className="text-right">Uploaded</TableHead>
                  <TableHead className="w-8" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {schemas.data.slice(0, 8).map((s) => (
                  <TableRow key={s.schema_id} className="group">
                    <TableCell className="font-medium">
                      <Link href={`/schemas/${s.schema_id}`} className="hover:underline">
                        v{s.version}
                      </Link>
                      <span className="ml-2 text-xs text-muted-foreground">OpenAPI {s.openapi_version}</span>
                    </TableCell>
                    <TableCell className="text-muted-foreground">{projectName(s.project_id)}</TableCell>
                    <TableCell className="text-right tabular-nums">{s.endpoint_count}</TableCell>
                    <TableCell className="text-right text-muted-foreground">{formatRelative(s.uploaded_at)}</TableCell>
                    <TableCell>
                      <Link href={`/schemas/${s.schema_id}`} aria-label={`Open v${s.version}`}>
                        <ArrowRightIcon className="size-4 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" />
                      </Link>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>
    </>
  );
}
