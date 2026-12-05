"use client";

import { FolderIcon, PlusIcon } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense } from "react";

import { CreateProjectDialog } from "@/components/app/create-project-dialog";
import { PageHeader } from "@/components/app/page-header";
import { ErrorState, TableSkeleton } from "@/components/app/states";
import { Button } from "@/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatDate, formatRelative } from "@/lib/format";
import { useProjects, useSchemas } from "@/lib/queries";

function ProjectsPageInner() {
  const router = useRouter();
  const params = useSearchParams();
  const createOpen = params.get("new") === "1";
  const setCreateOpen = (open: boolean) => router.replace(open ? "/projects?new=1" : "/projects");

  const projects = useProjects();
  const schemas = useSchemas();

  const statsFor = (id: string) => {
    const versions = schemas.data?.filter((s) => s.project_id === id) ?? [];
    return { count: versions.length, latest: versions[0] };
  };

  return (
    <>
      <PageHeader
        title="Projects"
        description="Each project holds the versions of one API spec, its verified hosts and variables."
        actions={
          <Button onClick={() => setCreateOpen(true)}>
            <PlusIcon /> New project
          </Button>
        }
      />
      <CreateProjectDialog open={createOpen} onOpenChange={setCreateOpen} />

      {projects.isPending ? (
        <TableSkeleton />
      ) : projects.error ? (
        <ErrorState error={projects.error} />
      ) : projects.data.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <FolderIcon />
            </EmptyMedia>
            <EmptyTitle>No projects yet</EmptyTitle>
            <EmptyDescription>Create a project, then upload your OpenAPI spec to generate a test suite.</EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Button onClick={() => setCreateOpen(true)}>
              <PlusIcon /> New project
            </Button>
          </EmptyContent>
        </Empty>
      ) : (
        <div className="rounded-lg border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead className="text-right">Spec versions</TableHead>
                <TableHead>Latest version</TableHead>
                <TableHead className="text-right">Created</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {projects.data.map((p) => {
                const { count, latest } = statsFor(p.id);
                return (
                  <TableRow key={p.id}>
                    <TableCell className="font-medium">
                      <Link href={`/projects/${p.id}`} className="hover:underline">
                        {p.name}
                      </Link>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{count}</TableCell>
                    <TableCell className="text-muted-foreground">
                      {latest ? `v${latest.version} · ${formatRelative(latest.uploaded_at)}` : "—"}
                    </TableCell>
                    <TableCell className="text-right text-muted-foreground">{formatDate(p.created_at)}</TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      )}
    </>
  );
}

export default function ProjectsPage() {
  return (
    <Suspense fallback={<TableSkeleton />}>
      <ProjectsPageInner />
    </Suspense>
  );
}
