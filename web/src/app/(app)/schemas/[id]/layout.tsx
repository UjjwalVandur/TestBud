"use client";

import Link from "next/link";
import { useParams, usePathname } from "next/navigation";

import { PageHeader } from "@/components/app/page-header";
import { RunDialog } from "@/components/app/run-dialog";
import { ErrorState } from "@/components/app/states";
import { Skeleton } from "@/components/ui/skeleton";
import { formatDate } from "@/lib/format";
import { useProject, useSchema } from "@/lib/queries";
import { cn } from "@/lib/utils";

export default function SchemaLayout({ children }: { children: React.ReactNode }) {
  const { id } = useParams<{ id: string }>();
  const pathname = usePathname();
  const schema = useSchema(id);
  const project = useProject(schema.data?.project_id);

  if (schema.error) return <ErrorState error={schema.error} title="Spec unavailable" />;
  if (schema.isPending) {
    return (
      <div className="flex flex-col gap-3">
        <Skeleton className="h-4 w-48" />
        <Skeleton className="h-7 w-72" />
        <Skeleton className="mt-4 h-9 w-96" />
      </div>
    );
  }

  const s = schema.data;
  const base = `/schemas/${id}`;
  const tabs = [
    { href: base, label: "Endpoints", exact: true },
    { href: `${base}/runs`, label: "Runs" },
    { href: `${base}/coverage`, label: "Coverage" },
    { href: `${base}/regression`, label: "Changes" },
  ];

  return (
    <>
      <PageHeader
        crumbs={[
          { label: "Projects", href: "/projects" },
          { label: project.data?.name ?? "Project", href: `/projects/${s.project_id}` },
          { label: `v${s.version}` },
        ]}
        title={`v${s.version}`}
        description={`OpenAPI ${s.openapi_version} · ${s.total_endpoints} endpoints · ${s.total_test_cases} generated tests · uploaded ${formatDate(s.uploaded_at)}`}
        actions={<RunDialog schemaId={id} projectId={s.project_id} />}
      />
      <nav className="mb-6 flex gap-1 border-b" aria-label="Spec sections">
        {tabs.map((t) => {
          const active = t.exact ? pathname === t.href : pathname.startsWith(t.href);
          return (
            <Link
              key={t.href}
              href={t.href}
              className={cn(
                "-mb-px border-b-2 px-3 py-2 text-sm font-medium transition-colors",
                active ? "border-primary text-foreground" : "border-transparent text-muted-foreground hover:text-foreground"
              )}
            >
              {t.label}
            </Link>
          );
        })}
      </nav>
      {children}
    </>
  );
}
