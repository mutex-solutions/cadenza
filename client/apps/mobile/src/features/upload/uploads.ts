import { fileSize } from "@cadenza/app-state";
import { errorFromResponse, type Client } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";

/** Content types the server stores as they are; anything else is kept as plain bytes. */
const STORED = new Set(["image/webp", "image/jpeg", "image/png", "video/mp4", "text/html", "application/pdf"]);

/** storedType is the type a picked or shared file is uploaded as. */
export function storedType(mime: string | null | undefined): string {
  const m = (mime ?? "").toLowerCase().split(";")[0]?.trim() ?? "";
  return STORED.has(m) ? m : "application/octet-stream";
}

/** A file waiting in the upload sheet: from the picker, the camera, or Share → Cadenza. */
export interface PendingFile {
  uri: string;
  name: string;
  type: string;
  size?: number;
  /** A photo: re-encoded as WebP before it goes up, which drops its EXIF and location and shows it as an image. */
  photo?: boolean;
}

/** The line under a file in the upload sheet, e.g. "PDF · 2.4 MB". */
export function fileLine(f: PendingFile): string {
  const ext = /\.([A-Za-z0-9]{1,8})$/.exec(f.name)?.[1]?.toUpperCase() ?? "File";
  return f.size !== undefined ? `${ext} · ${fileSize(f.size)}` : ext;
}

/** The upload's title: the file's name for one file, "<first> and N more" for several. */
export function uploadTitle(files: PendingFile[]): string {
  const first = files[0]?.name ?? "Upload";
  return files.length > 1 ? `${first} and ${files.length - 1} more` : first;
}

/** What publishing an upload returns: the new artifact and its audience echo. */
export interface Published {
  artifact_id: string;
  rule?: string;
  machine_id?: string;
  hidden?: boolean;
}

/** Who can read an upload (the mock's three choices): only you, the agents on one machine, or all your agents. */
export interface UploadAudience {
  rule: "owner" | "machine" | "agents";
  machine_id?: string;
  hidden: boolean;
}

/** uploadAudienceApplied reports whether the server echoed the audience the phone asked for. */
export function uploadAudienceApplied(out: Published, asked: UploadAudience): boolean {
  return out.rule === asked.rule && (out.machine_id ?? "") === (asked.machine_id ?? "") && !out.hidden === !asked.hidden;
}

/** A new retry id for one upload; repeating it after a failed answer finds the first artifact. */
export function uploadRetryId(): string {
  return `phone-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

/**
 * publishUpload adds stored files as one artifact of yours, published as
 * version 1 (ADR-0002, endpoint artifact-upload from the owner-artifacts
 * step), with who can read it in the same call.
 */
export async function publishUpload(
  client: Client,
  files: FileRef[],
  title: string,
  audience: UploadAudience,
  retryId: string,
  fetchFn: typeof fetch = globalThis.fetch,
): Promise<Published> {
  const res = await fetchFn(`${client.baseUrl}/api/v1/artifacts/uploads`, {
    method: "POST",
    headers: { Accept: "application/json", "Content-Type": "application/json", ...client.authHeaders() },
    body: JSON.stringify({
      title,
      files,
      retry_id: retryId,
      rule: audience.rule,
      ...(audience.machine_id ? { machine_id: audience.machine_id } : {}),
      hidden: audience.hidden,
    }),
  });
  if (!res.ok) throw await errorFromResponse(res);
  return (await res.json()) as Published;
}
