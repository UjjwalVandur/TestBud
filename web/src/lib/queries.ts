"use client";

import { useAuth } from "@clerk/nextjs";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo } from "react";

import { createApiClient, type ApiClient, type RunRequest } from "./api";
import { isActiveRun } from "./types";

/** Returns an API client authenticated with the current Clerk session. */
export function useApi(): ApiClient {
  const { getToken } = useAuth();
  return useMemo(() => createApiClient(() => getToken()), [getToken]);
}

/** Query keys, kept in one place so mutations invalidate the right data. */
export const keys = {
  projects: ["projects"] as const,
  project: (id: string) => ["projects", id] as const,
  targets: (projectId: string) => ["projects", projectId, "targets"] as const,
  schemas: (projectId?: string) => ["schemas", { projectId: projectId ?? null }] as const,
  allSchemas: ["schemas"] as const,
  schema: (id: string) => ["schema", id] as const,
  testCases: (endpointId: string) => ["testcases", endpointId] as const,
  runs: (schemaId: string) => ["schema", schemaId, "runs"] as const,
  run: (runId: string) => ["run", runId] as const,
  executions: (schemaId: string, runId?: string) => ["schema", schemaId, "executions", runId ?? "all"] as const,
  coverage: (schemaId: string) => ["schema", schemaId, "coverage"] as const,
  regression: (schemaId: string) => ["schema", schemaId, "regression"] as const,
  apiKeys: ["apikeys"] as const,
};

/* ── Projects ── */

export function useProjects() {
  const api = useApi();
  return useQuery({ queryKey: keys.projects, queryFn: () => api.listProjects() });
}

export function useProject(id: string | undefined) {
  const api = useApi();
  return useQuery({ queryKey: keys.project(id ?? ""), queryFn: () => api.getProject(id!), enabled: !!id });
}

export function useCreateProject() {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => api.createProject(name),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.projects }),
  });
}

export function useSetProjectVariables(projectId: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: Record<string, string>) => api.setProjectVariables(projectId, vars),
    onSuccess: (project) => qc.setQueryData(keys.project(projectId), project),
  });
}

/* ── Targets ── */

export function useTargets(projectId: string | undefined) {
  const api = useApi();
  return useQuery({
    queryKey: keys.targets(projectId ?? ""),
    queryFn: () => api.listTargets(projectId!),
    enabled: !!projectId,
  });
}

export function useAddTarget(projectId: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (host: string) => api.addTarget(projectId, host),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.targets(projectId) }),
  });
}

export function useVerifyTarget(projectId: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (targetId: string) => api.verifyTarget(projectId, targetId),
    onSettled: () => qc.invalidateQueries({ queryKey: keys.targets(projectId) }),
  });
}

/* ── Schemas ── */

export function useSchemas(projectId?: string) {
  const api = useApi();
  return useQuery({ queryKey: keys.schemas(projectId), queryFn: () => api.listSchemas(projectId) });
}

export function useSchema(id: string) {
  const api = useApi();
  return useQuery({ queryKey: keys.schema(id), queryFn: () => api.getSchema(id) });
}

export function useUploadSchema() {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { projectId: string; version: string; file: File }) =>
      api.uploadSchema(input.projectId, input.version, input.file),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.allSchemas }),
  });
}

export function useTestCases(endpointId: string, enabled: boolean) {
  const api = useApi();
  return useQuery({ queryKey: keys.testCases(endpointId), queryFn: () => api.getTestCases(endpointId), enabled });
}

/* ── Runs ── */

const RUNS_PAGE = 25;
const POLL_MS = 1500;

/** Run history, newest first, paged by queued_at. Refreshes while a run is active. */
export function useRuns(schemaId: string) {
  const api = useApi();
  return useInfiniteQuery({
    queryKey: keys.runs(schemaId),
    queryFn: ({ pageParam }) => api.listRuns(schemaId, { before: pageParam, limit: RUNS_PAGE }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => (last.length === RUNS_PAGE ? last[last.length - 1].queued_at : undefined),
    refetchInterval: (query) =>
      query.state.data?.pages.some((p) => p.some((r) => isActiveRun(r.status))) ? POLL_MS : false,
  });
}

/** One run; polls while it is queued or running. */
export function useRun(runId: string) {
  const api = useApi();
  return useQuery({
    queryKey: keys.run(runId),
    queryFn: () => api.getRun(runId),
    refetchInterval: (query) => (query.state.data && isActiveRun(query.state.data.status) ? POLL_MS : false),
  });
}

/** Executions of a schema or of one run; keeps refreshing while `live`. */
export function useExecutions(schemaId: string, runId?: string, live = false) {
  const api = useApi();
  return useQuery({
    queryKey: keys.executions(schemaId, runId),
    queryFn: () => api.listExecutions(schemaId, runId),
    refetchInterval: live ? POLL_MS * 2 : false,
  });
}

export function useCancelRun(schemaId: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (runId: string) => api.cancelRun(runId),
    onSettled: (_data, _err, runId) => {
      qc.invalidateQueries({ queryKey: keys.run(runId) });
      qc.invalidateQueries({ queryKey: keys.runs(schemaId) });
    },
  });
}

export function useStartRun(schemaId: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (run: RunRequest) => api.startRun(schemaId, run),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: keys.runs(schemaId) });
      qc.invalidateQueries({ queryKey: keys.coverage(schemaId) });
    },
  });
}

/* ── Analytics ── */

export function useCoverage(schemaId: string) {
  const api = useApi();
  return useQuery({ queryKey: keys.coverage(schemaId), queryFn: () => api.getCoverage(schemaId) });
}

export function useRegression(schemaId: string) {
  const api = useApi();
  return useQuery({ queryKey: keys.regression(schemaId), queryFn: () => api.getRegression(schemaId) });
}

/* ── API keys ── */

export function useApiKeys() {
  const api = useApi();
  return useQuery({ queryKey: keys.apiKeys, queryFn: () => api.listApiKeys() });
}

export function useCreateApiKey() {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => api.createApiKey(name),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.apiKeys }),
  });
}

export function useRevokeApiKey() {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api.revokeApiKey(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.apiKeys }),
  });
}
