import { BanIcon, CheckIcon, CircleDashedIcon, ClockIcon, LoaderIcon, XIcon } from "lucide-react";

import { cn } from "@/lib/utils";

const methodColors: Record<string, string> = {
  GET: "text-method-get bg-method-get/10",
  POST: "text-method-post bg-method-post/10",
  PUT: "text-method-put bg-method-put/10",
  PATCH: "text-method-patch bg-method-patch/10",
  DELETE: "text-method-delete bg-method-delete/10",
};

export function MethodBadge({ method, className }: { method: string; className?: string }) {
  const m = method.toUpperCase();
  return (
    <span
      className={cn(
        "inline-flex h-5 min-w-14 items-center justify-center rounded-md px-1.5 font-mono text-[11px] font-semibold tracking-wide",
        methodColors[m] ?? "bg-muted text-muted-foreground",
        className
      )}
    >
      {m}
    </span>
  );
}

const categoryColors: Record<string, string> = {
  positive: "text-cat-positive bg-cat-positive/10",
  negative: "text-cat-negative bg-cat-negative/10",
  boundary: "text-cat-boundary bg-cat-boundary/10",
  security: "text-cat-security bg-cat-security/10",
};

export function CategoryBadge({ category, className }: { category: string; className?: string }) {
  return (
    <span
      className={cn(
        "inline-flex h-5 items-center rounded-md px-1.5 text-[11px] font-medium capitalize",
        categoryColors[category] ?? "bg-muted text-muted-foreground",
        className
      )}
    >
      {category.replace("_", " ")}
    </span>
  );
}

export function ResultBadge({ passed }: { passed: boolean }) {
  return passed ? (
    <span className="inline-flex items-center gap-1 text-xs font-medium text-success">
      <CheckIcon className="size-3.5" /> Pass
    </span>
  ) : (
    <span className="inline-flex items-center gap-1 text-xs font-medium text-destructive">
      <XIcon className="size-3.5" /> Fail
    </span>
  );
}

export function RunStatusBadge({ status }: { status: string }) {
  const styles: Record<string, { label: string; className: string; icon: React.ReactNode }> = {
    completed: { label: "Completed", className: "text-success bg-success/10", icon: <CheckIcon /> },
    failed: { label: "Failed", className: "text-destructive bg-destructive/10", icon: <XIcon /> },
    running: { label: "Running", className: "text-primary bg-primary/10", icon: <LoaderIcon className="animate-spin" /> },
    queued: { label: "Queued", className: "text-muted-foreground bg-muted", icon: <ClockIcon /> },
    cancelled: { label: "Cancelled", className: "text-muted-foreground bg-muted", icon: <BanIcon /> },
  };
  const s = styles[status] ?? { label: status, className: "bg-muted text-muted-foreground", icon: <CircleDashedIcon /> };
  return (
    <span className={cn("inline-flex h-5 items-center gap-1 rounded-md px-1.5 text-[11px] font-medium [&_svg]:size-3", s.className)}>
      {s.icon}
      {s.label}
    </span>
  );
}

/** Thin horizontal bar showing passed / failed share. */
export function PassBar({ passed, failed, className }: { passed: number; failed: number; className?: string }) {
  const total = passed + failed;
  const p = total > 0 ? (passed / total) * 100 : 0;
  return (
    <div className={cn("flex h-1.5 w-full overflow-hidden rounded-full bg-muted", className)} aria-hidden="true">
      {total > 0 && (
        <>
          <div className="bg-success" style={{ width: `${p}%` }} />
          <div className="bg-destructive" style={{ width: `${100 - p}%` }} />
        </>
      )}
    </div>
  );
}
