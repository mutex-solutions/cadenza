import { looksLikeLink } from "@cadenza/app-state";
import { isPhotoFile } from "../../lib/photo";
import { storedType, type PendingFile } from "./uploads";

/** What Share → Cadenza sent (the parts of expo-share-intent's ShareIntent the app reads). */
export interface Shared {
  text?: string | null;
  webUrl?: string | null;
  files?: { fileName: string; mimeType: string; path: string; size: number | null }[] | null;
}

/** What the app does with it (R45, plan §2 Uploads): open a link, or upload files. */
export type SharedAction = { kind: "link"; text: string } | { kind: "files"; files: PendingFile[] } | { kind: "none" };

/** sharedAction turns something shared into Cadenza into what to do with it. Files win over text. */
export function sharedAction(s: Shared): SharedAction {
  if (s.files?.length) {
    return {
      kind: "files",
      files: s.files.map((f) => ({
        uri: /^[a-z]+:\/\//.test(f.path) ? f.path : `file://${f.path}`,
        name: f.fileName,
        type: storedType(f.mimeType),
        size: f.size ?? undefined,
        // Photos from the Photos share sheet keep their GPS: they're re-encoded before upload.
        ...(isPhotoFile(f.mimeType, f.fileName) ? { photo: true } : {}),
      })),
    };
  }
  const link = s.webUrl ?? (s.text && looksLikeLink(s.text) ? s.text.trim() : null);
  if (link) return { kind: "link", text: link };
  return { kind: "none" };
}
