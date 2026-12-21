import { looksLikeLink } from "@cadenza/app-state";
import { isPhotoFile } from "../../lib/photo";
import { storedType, type PendingFile } from "./uploads";

/** What Share → Cadenza sent (the parts of expo-share-intent's ShareIntent the app reads). Android can leave any part of a file out. */
export interface Shared {
  text?: string | null;
  webUrl?: string | null;
  files?: { fileName?: string | null; mimeType?: string | null; path?: string | null; size?: number | null }[] | null;
}

/** A shared file's name: its own, else the file name its path ends in, else a plain one. */
function sharedName(fileName: string | null | undefined, path: string, index: number): string {
  const own = fileName?.trim();
  if (own) return own;
  const last = path.split(/[?#]/)[0]?.split("/").pop() ?? "";
  return /^[^%:]+\.[A-Za-z0-9]{1,8}$/.test(last) ? last : `Shared file ${index + 1}`;
}

/** What the app does with it: open a link, or upload files. */
export type SharedAction = { kind: "link"; text: string } | { kind: "files"; files: PendingFile[] } | { kind: "none" };

/** sharedAction turns something shared into Cadenza into what to do with it. Files win over text. */
export function sharedAction(s: Shared): SharedAction {
  const files = (s.files ?? []).flatMap((f) => (f.path ? [{ ...f, path: f.path }] : []));
  if (files.length) {
    return {
      kind: "files",
      files: files.map((f, i) => {
        const name = sharedName(f.fileName, f.path, i);
        return {
          uri: /^[a-z]+:\/\//.test(f.path) ? f.path : `file://${f.path}`,
          name,
          type: storedType(f.mimeType),
          size: f.size ?? undefined,
          // Photos from the Photos share sheet keep their GPS: they're re-encoded before upload.
          ...(isPhotoFile(f.mimeType, name) ? { photo: true } : {}),
        };
      }),
    };
  }
  const link = s.webUrl ?? (s.text && looksLikeLink(s.text) ? s.text.trim() : null);
  if (link) return { kind: "link", text: link };
  return { kind: "none" };
}
