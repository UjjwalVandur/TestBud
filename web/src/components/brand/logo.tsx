import Link from "next/link";

import { cn } from "@/lib/utils";

/** TestBud wordmark: a check inside a bracket — "tests, verified". */
export function LogoMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" aria-hidden="true" className={cn("size-6", className)}>
      <rect x="1" y="1" width="22" height="22" rx="6" className="fill-primary" />
      <path d="M8 7H6.5v10H8M16 7h1.5v10H16" className="stroke-primary-foreground" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
      <path d="m9.5 12.2 1.8 1.8 3.4-3.6" className="stroke-primary-foreground" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

export function Logo({ href = "/", className }: { href?: string; className?: string }) {
  return (
    <Link href={href} className={cn("flex items-center gap-2 font-semibold tracking-tight", className)}>
      <LogoMark />
      <span>TestBud</span>
    </Link>
  );
}
