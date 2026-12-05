"use client";

import { FileUpIcon, LoaderIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useApi, useProjects, useUploadSchema } from "@/lib/queries";
import { cn } from "@/lib/utils";

const NEW_PROJECT = "__new__";
const MAX_BYTES = 5 * 1024 * 1024;

export function UploadSchemaDialog({
  open,
  onOpenChange,
  defaultProjectId,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  defaultProjectId?: string;
}) {
  const router = useRouter();
  const api = useApi();
  const projects = useProjects();
  const upload = useUploadSchema();

  const [projectChoice, setProjectChoice] = useState<string>(defaultProjectId ?? "");
  const [newProjectName, setNewProjectName] = useState("");
  const [version, setVersion] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [dragOver, setDragOver] = useState(false);
  const [creatingProject, setCreatingProject] = useState(false);

  // Fall back to the first project (or "new project") when nothing is chosen yet.
  const projectId = projectChoice || projects.data?.[0]?.id || NEW_PROJECT;
  const busy = upload.isPending || creatingProject;

  function pickFile(f: File | undefined) {
    if (!f) return;
    if (f.size > MAX_BYTES) {
      toast.error("Spec files are limited to 5 MB");
      return;
    }
    setFile(f);
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (!file) return;
    let target = projectId;
    if (target === NEW_PROJECT) {
      setCreatingProject(true);
      try {
        target = (await api.createProject(newProjectName)).id;
      } catch (err) {
        toast.error((err as Error).message);
        return;
      } finally {
        setCreatingProject(false);
      }
    }
    upload.mutate(
      { projectId: target, version, file },
      {
        onSuccess: (res) => {
          toast.success(`Spec uploaded · ${res.endpoint_count} endpoints`);
          onOpenChange(false);
          setFile(null);
          setVersion("");
          router.push(`/schemas/${res.schema_id}`);
        },
        onError: (err) => toast.error(err.message),
      }
    );
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>Upload API spec</DialogTitle>
            <DialogDescription>
              OpenAPI 3.x, Swagger 2.0 (JSON or YAML), or a Bruno collection (.bru / .zip). Tests are generated on
              upload.
            </DialogDescription>
          </DialogHeader>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="flex flex-col gap-2">
              <Label>Project</Label>
              <Select value={projectId} onValueChange={setProjectChoice}>
                <SelectTrigger className="w-full">
                  <SelectValue placeholder="Choose a project" />
                </SelectTrigger>
                <SelectContent>
                  {projects.data?.map((p) => (
                    <SelectItem key={p.id} value={p.id}>
                      {p.name}
                    </SelectItem>
                  ))}
                  <SelectItem value={NEW_PROJECT}>+ New project…</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="spec-version">Version</Label>
              <Input
                id="spec-version"
                value={version}
                onChange={(e) => setVersion(e.target.value)}
                placeholder="1.4.0 or a git SHA"
                maxLength={100}
                required
              />
            </div>
          </div>

          {projectId === NEW_PROJECT && (
            <div className="flex flex-col gap-2">
              <Label htmlFor="new-project">New project name</Label>
              <Input
                id="new-project"
                value={newProjectName}
                onChange={(e) => setNewProjectName(e.target.value)}
                placeholder="Payments API"
                maxLength={100}
                required
              />
            </div>
          )}

          <label
            onDragOver={(e) => {
              e.preventDefault();
              setDragOver(true);
            }}
            onDragLeave={() => setDragOver(false)}
            onDrop={(e) => {
              e.preventDefault();
              setDragOver(false);
              pickFile(e.dataTransfer.files[0]);
            }}
            className={cn(
              "flex cursor-pointer flex-col items-center justify-center gap-2 rounded-lg border border-dashed px-4 py-8 text-center transition-colors",
              dragOver ? "border-primary bg-accent" : "hover:bg-muted/50"
            )}
          >
            <input
              type="file"
              accept=".json,.yaml,.yml,.bru,.zip"
              className="sr-only"
              onChange={(e) => pickFile(e.target.files?.[0])}
            />
            <FileUpIcon className="size-5 text-muted-foreground" />
            {file ? (
              <p className="text-sm">
                <span className="font-medium">{file.name}</span>{" "}
                <span className="text-muted-foreground">· {(file.size / 1024).toFixed(1)} KB</span>
              </p>
            ) : (
              <p className="text-sm text-muted-foreground">
                Drop your spec here or <span className="font-medium text-foreground">browse</span>
              </p>
            )}
          </label>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !file || !version.trim()}>
              {busy && <LoaderIcon className="animate-spin" />}
              Upload & generate tests
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
