"use client";

import { PlusIcon, XIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

export interface KVRow {
  key: string;
  value: string;
}

export function toRows(map: Record<string, string> | undefined): KVRow[] {
  return Object.entries(map ?? {}).map(([key, value]) => ({ key, value }));
}

/** Converts rows to a map, dropping rows without a key. Returns undefined when empty. */
export function toMap(rows: KVRow[]): Record<string, string> | undefined {
  const entries = rows.filter((r) => r.key.trim()).map((r) => [r.key.trim(), r.value] as const);
  return entries.length ? Object.fromEntries(entries) : undefined;
}

export function KeyValueEditor({
  rows,
  onChange,
  keyPlaceholder = "Name",
  valuePlaceholder = "Value",
  addLabel = "Add",
  secret = false,
}: {
  rows: KVRow[];
  onChange: (rows: KVRow[]) => void;
  keyPlaceholder?: string;
  valuePlaceholder?: string;
  addLabel?: string;
  /** Mask values (e.g. auth headers). */
  secret?: boolean;
}) {
  const update = (i: number, patch: Partial<KVRow>) =>
    onChange(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)));

  return (
    <div className="flex flex-col gap-2">
      {rows.map((row, i) => (
        <div key={i} className="flex items-center gap-2">
          <Input
            value={row.key}
            onChange={(e) => update(i, { key: e.target.value })}
            placeholder={keyPlaceholder}
            className="font-mono text-xs"
            aria-label={keyPlaceholder}
          />
          <Input
            value={row.value}
            onChange={(e) => update(i, { value: e.target.value })}
            placeholder={valuePlaceholder}
            type={secret ? "password" : "text"}
            autoComplete="off"
            className="font-mono text-xs"
            aria-label={valuePlaceholder}
          />
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Remove"
            onClick={() => onChange(rows.filter((_, j) => j !== i))}
          >
            <XIcon />
          </Button>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="w-fit"
        onClick={() => onChange([...rows, { key: "", value: "" }])}
      >
        <PlusIcon /> {addLabel}
      </Button>
    </div>
  );
}
