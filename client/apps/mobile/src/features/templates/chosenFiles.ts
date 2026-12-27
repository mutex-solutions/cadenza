// The files chosen since the app started: the server gives an uploaded file out only once it is saved in something.
import { ApiError, type UploadItem, PlainError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";

const chosen = new Map<string, Pick<UploadItem, "data" | "type">>();
/** The page gets a file as text, all at once: a long video would stop the phone. */
const MOST = 8 << 20;

/** A photo's small copy is enough for the page beside a form. */
export function keepChosen(ref: FileRef, item: UploadItem): void {
  const own = item.preview ? { data: item.preview, type: "image/webp" } : item;
  if (own.data.size > MOST) return;
  for (const sha256 of [ref.sha256, ref.preview_sha256]) if (sha256) chosen.set(sha256, { data: own.data, type: own.type });
}

/** A Blob read from the phone does not always know its type. */
const dataUrl = ({ data, type }: Pick<UploadItem, "data" | "type">) =>
  new Promise<string>((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result).replace(/^[^,]*/, `data:${type};base64`));
    r.onerror = () => reject(new PlainError("The file couldn't be read."));
    r.readAsDataURL(data);
  });

/** Whether a page holds this file as a picture or a video. */
const drawn = (v: unknown, sha256: string): boolean => {
  if (!v || typeof v !== "object") return false;
  const f = v as Partial<FileRef>;
  if (f.sha256 === sha256 || f.preview_sha256 === sha256) return /^(image|video)\//.test(f.type ?? "");
  return Object.values(v).some((x) => drawn(x, sha256));
};

/**
 * A link for the page beside a form. A picture of a form kept from before the app was closed is not given out until the
 * page is made: its place stays empty, for nothing failed.
 */
export async function unsavedLink(sha256: string, view: unknown, link: () => Promise<string>): Promise<string> {
  const own = chosen.get(sha256);
  if (own) return dataUrl(own);
  try {
    return await link();
  } catch (e) {
    if (e instanceof ApiError && e.kind === "not_found" && drawn(view, sha256)) return new Promise<never>(() => undefined);
    throw e;
  }
}
