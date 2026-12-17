import type { Project } from "~/engine";

interface FailedRequest {
  data?: unknown;
  statusCode?: number;
}

// errorMessage is the message the backend sent with a failed request, the one of an error from our own code, or a
// generic one.
export function errorMessage(error: unknown): string {
  const failed = error instanceof Error ? (error as FailedRequest & Error) : undefined;
  const message = (failed?.data as { error?: unknown } | undefined)?.error;
  if (typeof message === "string" && message) {
    return message;
  }
  if (failed && failed.name !== "FetchError") {
    return failed.message;
  }
  if (failed?.statusCode) {
    return "The server can't answer right now, please try again later";
  }
  return "The server can't be reached. Check your connection and try again.";
}

// errorStatus is the HTTP status of a failed request, 0 when it never got an answer.
export function errorStatus(error: unknown): number {
  return (error as FailedRequest | undefined)?.statusCode ?? 0;
}

export interface OnlineProject {
  id: string;
  draft: unknown;
  version: number;
  published_at: string | null;
}

export interface Limits {
  image_size: number;
  audio_size: number;
  project_size: number;
  draft_days: number;
  contact_email: string;
}

const auth = (token: string) => ({ Authorization: `Bearer ${token}` });
const path = (id: string) => `/api/projects/${encodeURIComponent(id)}`;

export const api = {
  limits: () => $fetch<Limits>("/api/config"),
  health: () => $fetch<{ version: string; commit: string }>("/api/health"),
  create: (draft: Project) => $fetch<{ id: string; token: string; version: number }>("/api/projects", { method: "POST", body: { draft } }),
  get: (id: string, token: string) => $fetch<OnlineProject>(path(id), { headers: auth(token) }),
  save: (id: string, token: string, version: number, draft: Project) =>
    $fetch<{ version: number }>(path(id), { method: "PUT", headers: auth(token), body: { version, draft } }),
  remove: (id: string, token: string) => $fetch(path(id), { method: "DELETE", headers: auth(token) }),
  upload: (id: string, token: string, asset: string, blob: Blob) =>
    $fetch(`${path(id)}/assets/${asset}`, { method: "PUT", headers: { ...auth(token), "Content-Type": "application/octet-stream" }, body: blob }),
  publish: (id: string, token: string, version: number, poster: string) =>
    $fetch<{ published_at: string }>(`${path(id)}/publish`, { method: "POST", headers: auth(token), body: { version, poster } }),
  unpublish: (id: string, token: string) => $fetch(`${path(id)}/publish`, { method: "DELETE", headers: auth(token) }),
  // events streams the version of a project whenever it changes. It runs in the background, so it waits for the rest.
  events: (id: string, token: string, signal: AbortSignal) =>
    fetch(`${path(id)}/events`, { headers: auth(token), signal, cache: "no-store", priority: "low" } as RequestInit),
  share: (id: string) => $fetch<{ project: unknown; published_at: string }>(`/api/shares/${encodeURIComponent(id)}`),
};

export const assetURL = (project: string, asset: string) => `/api/assets/${encodeURIComponent(project)}/${asset}`;
export const shareURL = (id: string) => `${window.location.origin}/s/${id}`;
// The secret is behind the #, which browsers never send to a server.
export const editURL = (id: string, token: string) => `${window.location.origin}/edit/${id}#${token}`;
