"use client";

import { useCallback, useEffect, useState } from "react";
import { createApiKey, listApiKeys, revokeApiKey } from "@/lib/api";
import type { ApiKeyItem, CreatedApiKey } from "@/lib/types";

function formatDate(iso: string | null): string {
  if (!iso) return "Never";
  return new Date(iso).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export default function SettingsPage() {
  const [keys, setKeys] = useState<ApiKeyItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [name, setName] = useState("");
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<CreatedApiKey | null>(null);
  const [copied, setCopied] = useState(false);

  const refresh = useCallback(() => {
    listApiKeys()
      .then(setKeys)
      .catch((e: Error) => setError(e.message))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault();
    setCreating(true);
    setError("");
    try {
      const key = await createApiKey(name.trim() || "CLI key");
      setCreated(key);
      setCopied(false);
      setName("");
      refresh();
    } catch (ex: unknown) {
      setError((ex as Error).message);
    } finally {
      setCreating(false);
    }
  }

  async function handleRevoke(key: ApiKeyItem) {
    if (!window.confirm(`Revoke "${key.name}"? Anything using this key will stop working.`)) {
      return;
    }
    setError("");
    try {
      await revokeApiKey(key.id);
      if (created?.id === key.id) setCreated(null);
      refresh();
    } catch (ex: unknown) {
      setError((ex as Error).message);
    }
  }

  async function copyCreated() {
    if (!created) return;
    await navigator.clipboard.writeText(created.key);
    setCopied(true);
  }

  return (
    <div className="mx-auto max-w-3xl space-y-8">
      <div>
        <h1 className="text-3xl font-bold">Settings</h1>
        <p className="mt-2 text-[var(--text-secondary)]">
          Manage API keys for the TestBud CLI and programmatic access.
        </p>
      </div>

      {error && (
        <div className="rounded-xl bg-[var(--accent-rose)]/10 border border-[var(--accent-rose)]/20 px-5 py-4 text-sm text-[var(--accent-rose)]">
          {error}
        </div>
      )}

      <div className="glass-card p-6">
        <h2 className="mb-1 text-xl font-bold">API keys</h2>
        <p className="mb-5 text-sm text-[var(--text-secondary)]">
          Send a key in the <code>X-API-Key</code> header. Keys are stored hashed, so the full
          key is shown only once when you create it.
        </p>

        <form onSubmit={handleCreate} className="mb-6 flex gap-3">
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Key name, e.g. GitHub Actions"
            maxLength={64}
            className="flex-1"
          />
          <button type="submit" disabled={creating} className="btn-primary whitespace-nowrap">
            {creating ? "Creating…" : "Create key"}
          </button>
        </form>

        {created && (
          <div className="mb-6 rounded-xl border border-[var(--accent-emerald)]/30 bg-[var(--accent-emerald)]/10 p-4">
            <p className="mb-2 text-sm font-semibold text-[var(--accent-emerald)]">
              Copy your new key now. You won&apos;t be able to see it again.
            </p>
            <div className="flex items-center gap-3">
              <input
                readOnly
                value={created.key}
                onFocus={(e) => e.currentTarget.select()}
                className="flex-1 font-mono text-sm"
              />
              <button type="button" onClick={copyCreated} className="btn-secondary whitespace-nowrap">
                {copied ? "Copied" : "Copy"}
              </button>
            </div>
          </div>
        )}

        {loading ? (
          <p className="text-sm text-[var(--text-muted)]">Loading keys…</p>
        ) : keys.length === 0 ? (
          <p className="text-sm text-[var(--text-muted)]">No active keys yet.</p>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-xs text-[var(--text-muted)]">
                <th className="pb-2 font-medium">Name</th>
                <th className="pb-2 font-medium">Key</th>
                <th className="pb-2 font-medium">Created</th>
                <th className="pb-2 font-medium">Last used</th>
                <th className="pb-2" />
              </tr>
            </thead>
            <tbody>
              {keys.map((k) => (
                <tr key={k.id} className="border-t border-[var(--border-subtle)]">
                  <td className="py-3">{k.name}</td>
                  <td className="py-3 font-mono text-xs">{k.prefix}…</td>
                  <td className="py-3 text-[var(--text-secondary)]">{formatDate(k.created_at)}</td>
                  <td className="py-3 text-[var(--text-secondary)]">{formatDate(k.last_used_at)}</td>
                  <td className="py-3 text-right">
                    <button
                      type="button"
                      onClick={() => handleRevoke(k)}
                      className="text-xs font-medium text-[var(--accent-rose)] hover:underline"
                    >
                      Revoke
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}
