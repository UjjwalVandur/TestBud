import { CheckIcon, XIcon } from "lucide-react";

import { CategoryBadge, MethodBadge } from "@/components/app/badges";

const spec = `paths:
  /pets:
    post:
      requestBody:
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/Pet'
      responses:
        "201": { description: Created }
components:
  schemas:
    Pet:
      required: [name]
      properties:
        name: { type: string, maxLength: 100 }
        age:  { type: integer, minimum: 0 }`;

const results = [
  { pass: true, category: "positive", name: "Valid request", expected: "201", got: 201 },
  { pass: true, category: "negative", name: "Missing required body field `name`", expected: "4xx", got: 400 },
  { pass: true, category: "boundary", name: "Body field `age` below minimum (-1)", expected: "4xx", got: 422 },
  {
    pass: false,
    category: "boundary",
    name: "Body field `name` above maxLength (101)",
    expected: "4xx",
    got: 201,
    reason: "expected status 4xx, got 201",
  },
  { pass: true, category: "security", name: "SQL injection payload in string inputs", expected: "< 500", got: 400 },
  { pass: true, category: "negative", name: "Malformed JSON body", expected: "4xx", got: 400 },
];

/** Static illustration of a spec and the run TestBud produces from it. */
export function RunPreview() {
  return (
    <div className="overflow-hidden rounded-xl border bg-card shadow-2xl shadow-primary/5">
      <div className="flex items-center gap-1.5 border-b bg-muted/40 px-4 py-2.5">
        <span className="size-2.5 rounded-full bg-border" />
        <span className="size-2.5 rounded-full bg-border" />
        <span className="size-2.5 rounded-full bg-border" />
        <span className="ml-3 text-xs text-muted-foreground">petstore · v1.2.0 · run #18</span>
      </div>
      <div className="grid md:grid-cols-[minmax(0,0.8fr)_minmax(0,1.2fr)]">
        <pre className="overflow-x-auto border-b bg-muted/20 p-4 text-[11px] leading-relaxed text-muted-foreground md:border-r md:border-b-0">
          <code>{spec}</code>
        </pre>
        <div className="flex flex-col">
          <div className="flex items-center gap-2 border-b px-4 py-2.5">
            <MethodBadge method="POST" />
            <code className="text-xs">/pets</code>
            <span className="ml-auto text-xs text-muted-foreground">
              <span className="text-success">5 passed</span> · <span className="text-destructive">1 failed</span>
            </span>
          </div>
          <ul className="divide-y text-xs">
            {results.map((r) => (
              <li key={r.name} className="px-4 py-2">
                <div className="flex items-center gap-2">
                  {r.pass ? (
                    <CheckIcon className="size-3.5 shrink-0 text-success" />
                  ) : (
                    <XIcon className="size-3.5 shrink-0 text-destructive" />
                  )}
                  <CategoryBadge category={r.category} className="hidden sm:inline-flex" />
                  <span className="min-w-0 flex-1">{r.name}</span>
                  <span className="shrink-0 font-mono text-[10px] text-muted-foreground">
                    {r.expected} → <span className={r.pass ? "text-success" : "text-destructive"}>{r.got}</span>
                  </span>
                </div>
                {r.reason && (
                  <p className="mt-1 pl-5.5 font-mono text-[10px] text-destructive">
                    {r.reason} — the API accepted a 101-character name
                  </p>
                )}
              </li>
            ))}
          </ul>
        </div>
      </div>
    </div>
  );
}
