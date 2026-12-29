// A small picture read by the app itself, so that every address on the way to it is one of its source's.
import { fetchFile, withTimeLimit, type FileAt } from "@cadenza/app-transport";

export interface Picture {
  /** Where it is in the end. */
  at: string;
  /** Its bytes as base64; not there for a big one, which the phone draws from where it is. */
  base64?: string;
}

const READ_MS = 60_000;

/** The bytes of a blob as base64. React Native's Blob gives them only through a data: link. */
export const base64Of = (blob: Blob): Promise<string> =>
  new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result).replace(/^[^,]*,/, ""));
    r.onerror = () => reject(new Error("the bytes can't be read"));
    r.readAsDataURL(blob);
  });

/** Reads the picture at url, only from addresses ok takes. One that says it is over max bytes is not read. */
export async function pictureAt(url: string, ok: FileAt, max: number): Promise<Picture> {
  let at = url;
  const own: FileAt = async (next) => {
    const takes = await ok(next);
    if (takes) at = next;
    return takes;
  };
  const ctl = new AbortController();
  try {
    return await withTimeLimit(READ_MS, async () => {
      const res = await fetchFile(url, own, { signal: ctl.signal, credentials: "omit" });
      if (Number(res.headers.get("content-length")) > max) return { at };
      return { at, base64: await base64Of(await res.blob()) };
    });
  } finally {
    // The rest of a big one, or of one that takes too long, is not fetched.
    ctl.abort();
  }
}
