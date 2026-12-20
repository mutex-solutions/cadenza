import { uploadFiles } from "@cadenza/app-transport";
import { endpoints } from "@cadenza/app-transport/api";
import type { Owner } from "./owner.ts";
import { ownArtifacts, type OwnKey } from "./scenario.ts";

/** The owner-artifact endpoints this seed needs (step 2, ADR-0002). */
const needed = ["artifact-upload", "draft-save", "draft-publish"];

/**
 * Seeds your own uploads and canvases (u1–u4) through the real API. Returns
 * nothing while the server lacks the endpoints, so tests that need them stay
 * marked fixme until then.
 */
export async function seedOwnArtifacts(owner: Owner): Promise<Partial<Record<OwnKey, string>>> {
  if (!needed.every((n) => n in endpoints)) return {};
  const ids: Partial<Record<OwnKey, string>> = {};
  for (const [key, a] of Object.entries(ownArtifacts) as [OwnKey, (typeof ownArtifacts)[OwnKey]][]) {
    ids[key] = a.kind === "canvas" ? await canvas(owner, a.title, a.body) : await upload(owner, a.title, a.file);
  }
  return ids;
}

async function canvas(owner: Owner, title: string, body: string): Promise<string> {
  const draft = await call<{ id: string }>(owner, "POST", "/api/v1/drafts", { title, body });
  return (await call<{ artifact_id: string }>(owner, "POST", `/api/v1/drafts/${draft.id}/publish`)).artifact_id;
}

async function upload(owner: Owner, title: string, content: string): Promise<string> {
  const name = title.replace(/\.\w+$/, ".txt");
  const files = await uploadFiles(owner.client, [{ data: new Blob([content]), name, type: "application/octet-stream" }]);
  return (await call<{ artifact_id: string }>(owner, "POST", "/api/v1/artifacts/uploads", { title, files })).artifact_id;
}

/** A call to an endpoint the typed client does not know yet (it is generated from main's spec). */
async function call<T>(owner: Owner, method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(owner.client.baseUrl + path, {
    method,
    headers: { authorization: `Bearer ${owner.token}`, "content-type": "application/json" },
    body: body === undefined ? null : JSON.stringify(body),
  });
  if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${await res.text()}`);
  return (await res.json()) as T;
}
