import Link from "next/link";

import { Logo } from "@/components/brand/logo";
import { AuthButtons } from "@/components/marketing/auth-buttons";
import { ThemeToggle } from "@/components/theme-toggle";

const nav = [
  { href: "#how-it-works", label: "How it works" },
  { href: "#features", label: "Features" },
  { href: "#ci", label: "CI" },
  { href: "#faq", label: "FAQ" },
];

export default function MarketingLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-svh flex-col">
      <header className="sticky top-0 z-30 border-b bg-background/85 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-6xl items-center gap-6 px-4 md:px-8">
          <Logo />
          <nav className="hidden items-center gap-5 text-sm text-muted-foreground md:flex">
            {nav.map((n) => (
              <a key={n.href} href={n.href} className="transition-colors hover:text-foreground">
                {n.label}
              </a>
            ))}
          </nav>
          <div className="ml-auto flex items-center gap-1">
            <ThemeToggle />
            <AuthButtons />
          </div>
        </div>
      </header>
      <main className="flex-1">{children}</main>
      <footer className="border-t">
        <div className="mx-auto flex max-w-6xl flex-col gap-4 px-4 py-8 text-sm text-muted-foreground md:flex-row md:items-center md:justify-between md:px-8">
          <Logo className="text-foreground" />
          <div className="flex flex-wrap gap-5">
            <a href="https://github.com/UjjwalVandur/TestBud#readme" target="_blank" rel="noreferrer" className="hover:text-foreground">
              Documentation
            </a>
            <Link href="/sign-in" className="hover:text-foreground">
              Sign in
            </Link>
          </div>
          <p>© {new Date().getFullYear()} TestBud</p>
        </div>
      </footer>
    </div>
  );
}
