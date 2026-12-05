import {
  ArrowRightIcon,
  FileCheck2Icon,
  FingerprintIcon,
  GitCompareIcon,
  ListChecksIcon,
  ShieldCheckIcon,
  TerminalSquareIcon,
} from "lucide-react";

import { PrimaryCta } from "@/components/marketing/auth-buttons";
import { RunPreview } from "@/components/marketing/run-preview";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { Button } from "@/components/ui/button";

const steps = [
  {
    title: "Upload your spec",
    body: "OpenAPI 3.x, Swagger 2.0 or a Bruno collection. Every $ref is resolved, so models defined under components are fully tested.",
  },
  {
    title: "Get a generated test suite",
    body: "Named rules produce positive, negative, boundary and security cases for every endpoint — the same spec always yields the same tests.",
  },
  {
    title: "Run it and read the failures",
    body: "Each failure says what was expected, what came back and why it matters, with an excerpt of the response.",
  },
];

const features = [
  {
    icon: FileCheck2Icon,
    title: "Expectations from your spec",
    body: "A valid POST expects the 201 you documented, not a hard-coded 200. Invalid input must be rejected with a 4xx, never accepted or answered with a 5xx.",
  },
  {
    icon: ListChecksIcon,
    title: "Response schema validation",
    body: "Response bodies are checked against the schema documented for the returned status code — missing fields and wrong types are reported field by field.",
  },
  {
    icon: FingerprintIcon,
    title: "Deterministic, named rules",
    body: "Values come from your examples, defaults and enums. Every case has a stable rule ID and key, so runs are comparable over time.",
  },
  {
    icon: ShieldCheckIcon,
    title: "Security probes, safely",
    body: "Missing-credential, cross-user, SQL injection, reflected XSS, oversized-body and brute-force checks — only against hosts you have verified you own.",
  },
  {
    icon: GitCompareIcon,
    title: "Know what changed",
    body: "Upload a new version and see added, removed and changed endpoints. Tests regenerate only for what changed.",
  },
  {
    icon: TerminalSquareIcon,
    title: "Built for CI",
    body: "The CLI uploads your spec, runs the suite and exits non-zero below your pass-rate threshold — one step in any pipeline.",
  },
];

const ciSnippet = `- name: API contract tests
  run: |
    go run github.com/UjjwalVandur/TestBud/cmd/cli@latest \\
      --api-url "$TESTBUD_API_URL" \\
      --api-key "$TESTBUD_API_KEY" \\
      --project-id "$TESTBUD_PROJECT" \\
      --version "$GITHUB_SHA" \\
      --schema-file ./openapi.yaml \\
      --target-url "$STAGING_URL" \\
      --fail-threshold 95`;

const faqs = [
  {
    q: "Which spec formats are supported?",
    a: "OpenAPI 3.0 and 3.1, Swagger 2.0 (JSON or YAML), and Bruno collections (.bru files or a .zip). Files up to 5 MB.",
  },
  {
    q: "Will TestBud send traffic to any URL I give it?",
    a: "No. Before the first run against a host, you prove you control it with a DNS TXT record or a file under /.well-known. Private and internal addresses are always refused.",
  },
  {
    q: "Do you store my API credentials?",
    a: "No. Auth headers are sent with a single run and never persisted. TestBud API keys are stored only as hashes.",
  },
  {
    q: "My endpoints need real IDs — how do positive tests work?",
    a: "Set project variables such as petId = 42. They replace generated path, query and header values with the same name, except where a test intentionally sends a specific value.",
  },
  {
    q: "Does it use AI to generate tests?",
    a: "No. Generation is rule-based and deterministic: the same spec always produces the same tests, which keeps results reviewable and comparable between runs.",
  },
];

export default function LandingPage() {
  return (
    <>
      {/* Hero */}
      <section className="relative overflow-hidden border-b">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 bg-[linear-gradient(to_right,var(--border)_1px,transparent_1px),linear-gradient(to_bottom,var(--border)_1px,transparent_1px)] [mask-image:radial-gradient(ellipse_at_top,black_20%,transparent_70%)] bg-[size:48px_48px] opacity-60"
        />
        <div className="relative mx-auto grid max-w-6xl items-center gap-12 px-4 py-16 md:px-8 md:py-24 lg:grid-cols-[1fr_1.15fr]">
          <div className="flex flex-col items-start gap-6">
            <span className="rounded-full border bg-background px-3 py-1 text-xs text-muted-foreground">
              OpenAPI → test suite, in one upload
            </span>
            <h1 className="text-4xl leading-[1.1] font-semibold tracking-tight text-balance md:text-5xl">
              Your API spec already describes the tests. TestBud runs them.
            </h1>
            <p className="max-w-xl text-lg text-pretty text-muted-foreground">
              Upload an OpenAPI spec and get positive, negative, boundary and security tests for every endpoint —
              executed against your API, with every response checked against the contract you wrote.
            </p>
            <div className="flex flex-wrap items-center gap-3">
              <PrimaryCta />
              <Button asChild variant="outline" size="lg" className="h-10 px-4">
                <a href="#how-it-works">
                  How it works <ArrowRightIcon />
                </a>
              </Button>
            </div>
          </div>
          <RunPreview />
        </div>
      </section>

      {/* How it works */}
      <section id="how-it-works" className="mx-auto max-w-6xl scroll-mt-16 px-4 py-20 md:px-8">
        <h2 className="text-2xl font-semibold tracking-tight md:text-3xl">How it works</h2>
        <p className="mt-2 max-w-2xl text-muted-foreground">No test code to write or maintain. Your spec is the source of truth.</p>
        <ol className="mt-10 grid gap-6 md:grid-cols-3">
          {steps.map((s, i) => (
            <li key={s.title} className="relative rounded-lg border p-6">
              <span className="flex size-7 items-center justify-center rounded-md bg-primary text-sm font-semibold text-primary-foreground">
                {i + 1}
              </span>
              <h3 className="mt-4 font-medium">{s.title}</h3>
              <p className="mt-2 text-sm text-muted-foreground">{s.body}</p>
            </li>
          ))}
        </ol>
      </section>

      {/* Features */}
      <section id="features" className="scroll-mt-16 border-y bg-muted/30">
        <div className="mx-auto max-w-6xl px-4 py-20 md:px-8">
          <h2 className="text-2xl font-semibold tracking-tight md:text-3xl">Tests that tell you something</h2>
          <p className="mt-2 max-w-2xl text-muted-foreground">
            A failing check should point at a real problem in your API — not at the test generator.
          </p>
          <div className="mt-10 grid gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-2 lg:grid-cols-3">
            {features.map((f) => (
              <div key={f.title} className="bg-background p-6">
                <f.icon className="size-5 text-primary" />
                <h3 className="mt-4 font-medium">{f.title}</h3>
                <p className="mt-2 text-sm text-muted-foreground">{f.body}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* CI */}
      <section id="ci" className="mx-auto grid max-w-6xl scroll-mt-16 items-center gap-10 px-4 py-20 md:px-8 lg:grid-cols-2">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight md:text-3xl">Gate every pull request on your contract</h2>
          <p className="mt-3 text-muted-foreground">
            Create an API key, add one step to your pipeline, and fail the build when the pass rate drops below your
            threshold. Results gate on that run only, and each failure is listed with its reason.
          </p>
          <ul className="mt-6 flex flex-col gap-2 text-sm">
            <li>
              <code className="rounded bg-muted px-1.5 py-0.5 text-xs">0</code> pass rate at or above threshold
            </li>
            <li>
              <code className="rounded bg-muted px-1.5 py-0.5 text-xs">1</code> below threshold — the pipeline fails
            </li>
            <li>
              <code className="rounded bg-muted px-1.5 py-0.5 text-xs">2</code> configuration or network error
            </li>
          </ul>
        </div>
        <pre className="overflow-x-auto rounded-xl border bg-muted/40 p-5 text-xs leading-relaxed">
          <code>{ciSnippet}</code>
        </pre>
      </section>

      {/* FAQ */}
      <section id="faq" className="scroll-mt-16 border-t bg-muted/30">
        <div className="mx-auto max-w-3xl px-4 py-20 md:px-8">
          <h2 className="text-2xl font-semibold tracking-tight md:text-3xl">Questions</h2>
          <Accordion type="single" collapsible className="mt-8">
            {faqs.map((f) => (
              <AccordionItem key={f.q} value={f.q}>
                <AccordionTrigger className="text-left">{f.q}</AccordionTrigger>
                <AccordionContent className="text-muted-foreground">{f.a}</AccordionContent>
              </AccordionItem>
            ))}
          </Accordion>
        </div>
      </section>

      {/* Final CTA */}
      <section className="mx-auto flex max-w-6xl flex-col items-center gap-5 px-4 py-20 text-center md:px-8">
        <h2 className="text-2xl font-semibold tracking-tight text-balance md:text-3xl">See what your spec says your API gets wrong.</h2>
        <PrimaryCta />
      </section>
    </>
  );
}
