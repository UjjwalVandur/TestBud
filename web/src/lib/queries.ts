"use client";

import { useAuth } from "@clerk/nextjs";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo } from "react";

import { createApiClient, type ApiClient, type RunRequest } from "./api";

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

export function useRuns(schemaId: string) {
  const api = useApi();
  return useQuery({ queryKey: keys.runs(schemaId), queryFn: () => api.listRuns(schemaId) });
}

export function useExecutions(schemaId: string, runId?: string) {
  const api = useApi();
  return useQuery({
    queryKey: keys.executions(schemaId, runId),
    queryFn: () => api.listExecutions(schemaId, runId),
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
