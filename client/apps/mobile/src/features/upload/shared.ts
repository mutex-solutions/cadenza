import { looksLikeLink } from "@cadenza/app-state";
import { isPhotoFile } from "../../lib/photo";
import { storedType, type PendingFile } from "./uploads";

/** What Share → Cadenza sent, as src/native/sharedIn.ts gives it. Android can leave any part of a file out. */
export interface Shared {
  /** Android's type for the whole share, e.g. "text/plain". */
  type?: string | null;
  text?: string | null;
  webUrl?: string | null;
  files?:
    | {
        fileName?: string | null;
        mimeType?: string | null;
        path?: string | null;
        size?: number | null;
        /** The other app didn't give the whole file: there is nothing to upload, only something to say. */
        unreadable?: boolean;
      }[]
    | null;
}

/** The link in shared text: the text itself, or the first web address in it ("Have a look: https://…"). */
function linkIn(text: string): string | null {
  if (looksLikeLink(text)) return text.trim();
  return /https?:\/\/[^\s<>"]+/i.exec(text)?.[0].replace(/[.,;:!?)\]}'’”]+$/, "") ?? null;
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

/**
 * sharedAction turns something shared into Cadenza into what to do with it. Files win over text, except beside a
 * link shared as text: the file is then only its picture.
 */
export function sharedAction(s: Shared): SharedAction {
  const files = (s.files ?? []).flatMap((f) => (f.path || f.unreadable ? [{ ...f, path: f.path ?? "" }] : []));
  const link = s.webUrl ?? (s.text ? linkIn(s.text) : null);
  if (files.length && !(link && s.type === "text/plain")) {
    return {
      kind: "files",
      files: files.map((f, i) => {
        const name = sharedName(f.fileName, f.path, i);
        return {
          uri: /^[a-z]+:\/\//.test(f.path) ? f.path : `file://${f.path}`,
          name,
          type: storedType(f.mimeType, name),
          size: f.size ?? undefined,
          ...(f.unreadable ? { problem: "Couldn't be read. Not uploaded." } : {}),
          // Photos from the Photos share sheet keep their GPS: they're re-encoded before upload.
          ...(isPhotoFile(f.mimeType, name) ? { photo: true } : {}),
        };
      }),
    };
  }
  if (link) return { kind: "link", text: link };
  return { kind: "none" };
}
