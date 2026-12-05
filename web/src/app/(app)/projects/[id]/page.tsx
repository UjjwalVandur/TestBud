"use client";

import { FileCode2Icon, LoaderIcon, PlusIcon, UploadIcon } from "lucide-react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { KeyValueEditor, toMap, toRows, type KVRow } from "@/components/app/key-value-editor";
import { PageHeader } from "@/components/app/page-header";
import { ErrorState, TableSkeleton } from "@/components/app/states";
import { TargetVerification } from "@/components/app/target-verification";
import { UploadSchemaDialog } from "@/components/app/upload-schema-dialog";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { formatDate, formatRelative } from "@/lib/format";
import { useAddTarget, useProject, useSchemas, useSetProjectVariables, useTargets } from "@/lib/queries";
import type { Project } from "@/lib/types";

export default function ProjectPage() {
  const { id } = useParams<{ id: string }>();
  const project = useProject(id);
  const [uploadOpen, setUploadOpen] = useState(false);

  if (project.isPending) return <TableSkeleton />;
  if (project.error) return <ErrorState error={project.error} title="Project unavailable" />;

  return (
    <>
      <PageHeader
        crumbs={[{ label: "Projects", href: "/projects" }, { label: project.data.name }]}
        title={project.data.name}
        description={`Created ${formatDate(project.data.created_at)}`}
        actions={
          <Button onClick={() => setUploadOpen(true)}>
            <UploadIcon /> Upload spec version
          </Button>
        }
      />
      <UploadSchemaDialog open={uploadOpen} onOpenChange={setUploadOpen} defaultProjectId={id} />

      <Tabs defaultValue="versions">
        <TabsList variant="line" className="w-full justify-start border-b">
          <TabsTrigger value="versions">Spec versions</TabsTrigger>
          <TabsTrigger value="targets">Hosts</TabsTrigger>
          <TabsTrigger value="variables">Variables</TabsTrigger>
        </TabsList>
        <TabsContent value="versions" className="mt-4">
          <Versions projectId={id} onUpload={() => setUploadOpen(true)} />
        </TabsContent>
        <TabsContent value="targets" className="mt-4">
          <Targets projectId={id} />
        </TabsContent>
        <TabsContent value="variables" className="mt-4">
          <Variables project={project.data} />
        </TabsContent>
      </Tabs>
    </>
  );
}

function Versions({ projectId, onUpload }: { projectId: string; onUpload: () => void }) {
  const schemas = useSchemas(projectId);
  if (schemas.isPending) return <TableSkeleton />;
  if (schemas.error) return <ErrorState error={schemas.error} />;
  if (schemas.data.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <FileCode2Icon />
          </EmptyMedia>
          <EmptyTitle>No spec versions yet</EmptyTitle>
          <EmptyDescription>Upload an OpenAPI or Swagger file to generate this project&apos;s test suite.</EmptyDescription>
        </EmptyHeader>
        <EmptyContent>
          <Button onClick={onUpload}>
            <UploadIcon /> Upload spec
          </Button>
        </EmptyContent>
      </Empty>
    );
  }
  return (
    <div className="rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Version</TableHead>
            <TableHead>Format</TableHead>
            <TableHead className="text-right">Endpoints</TableHead>
            <TableHead className="text-right">Uploaded</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {schemas.data.map((s, i) => (
            <TableRow key={s.schema_id}>
              <TableCell className="font-medium">
                <Link href={`/schemas/${s.schema_id}`} className="hover:underline">
                  v{s.version}
                </Link>
                {i === 0 && <span className="ml-2 rounded bg-accent px-1.5 py-0.5 text-[11px] text-accent-foreground">latest</span>}
              </TableCell>
              <TableCell className="text-muted-foreground">OpenAPI {s.openapi_version}</TableCell>
              <TableCell className="text-right tabular-nums">{s.endpoint_count}</TableCell>
              <TableCell className="text-right text-muted-foreground">{formatRelative(s.uploaded_at)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}

function Targets({ projectId }: { projectId: string }) {
  const targets = useTargets(projectId);
  const add = useAddTarget(projectId);
  const [host, setHost] = useState("");

  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle>Verified hosts</CardTitle>
          <CardDescription>
            Runs may only send traffic to hosts this project has proven it controls, via a DNS TXT record or an HTTPS
            file.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            className="flex gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              add.mutate(host, {
                onSuccess: () => setHost(""),
                onError: (err) => toast.error(err.message),
              });
            }}
          >
            <Input value={host} onChange={(e) => setHost(e.target.value)} placeholder="api.example.com" required />
            <Button type="submit" variant="outline" disabled={add.isPending}>
              {add.isPending ? <LoaderIcon className="animate-spin" /> : <PlusIcon />}
              Add host
            </Button>
          </form>
        </CardContent>
      </Card>

      {targets.isPending ? (
        <TableSkeleton rows={2} />
      ) : targets.error ? (
        <ErrorState error={targets.error} />
      ) : (
        targets.data.map((t) => (
          <Card key={t.id}>
            <CardContent>
              <TargetVerification projectId={projectId} target={t} />
            </CardContent>
          </Card>
        ))
      )}
    </div>
  );
}

function Variables({ project }: { project: Project }) {
  const save = useSetProjectVariables(project.id);
  const [rows, setRows] = useState<KVRow[]>(() => toRows(project.variables));

  return (
    <Card>
      <CardHeader>
        <CardTitle>Variables</CardTitle>
        <CardDescription>
          Real values for generated path, query and header parameters with the same name — for example an existing{" "}
          <code className="rounded bg-muted px-1 text-xs">petId</code> — so positive tests address resources that
          exist. Values a test deliberately sets (boundaries, wrong types) are never replaced.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <KeyValueEditor rows={rows} onChange={setRows} keyPlaceholder="Parameter name" valuePlaceholder="Value" addLabel="Add variable" />
        <div className="flex justify-end">
          <Button
            onClick={() =>
              save.mutate(toMap(rows) ?? {}, {
                onSuccess: () => toast.success("Variables saved"),
                onError: (err) => toast.error(err.message),
              })
            }
            disabled={save.isPending}
          >
            {save.isPending && <LoaderIcon className="animate-spin" />}
            Save variables
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
