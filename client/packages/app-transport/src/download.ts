import { PlainError } from "./apiError.ts";
import { FILE_LIMIT_MS, withTimeLimit } from "./timeLimit.ts";

/** This computer or phone itself, as an address names it once it is parsed. */
const HERE = /^(localhost|.+\.localhost|127\.[\d.]+|0\.0\.0\.0|\[::1?\]|\[::ffff:7f[\da-f]{2}:[\da-f]+\])$/;

/**
 * Whether url can be where the source at from keeps a file: there, or in a storage of its own at any other web address.
 * Never on this device, unless the source is too, and never on own, the server a copy goes to.
 */
export function fileLinkOk(url: string, from: string, own?: string): boolean {
  try {
    const [file, source] = [new URL(url), new URL(from)];
    if (!/^https?:$/.test(file.protocol) || file.username || file.password) return false;
    if (file.origin === source.origin) return true;
    return !(HERE.test(file.hostname) && !HERE.test(source.hostname)) && !(own && file.origin === new URL(own).origin);
  } catch {
    return false;
  }
}

/**
 * Fetches an exported copy from its link, for Save a copy. Any failure, or ten minutes without the whole file, reads the
 * same. from: the source that gave the link, own: the server the copy goes to (fileLinkOk).
 */
export async function downloadCopy(url: string, from?: string, own?: string): Promise<Blob> {
  try {
    if (from && !fileLinkOk(url, from, own)) throw new Error("not a link of the source's");
    return await withTimeLimit(FILE_LIMIT_MS, async (signal) => {
      const res = await fetch(url, { signal });
      if (!res.ok) throw new Error(`status ${res.status}`);
      return res.blob();
    });
  } catch {
    throw new PlainError("The copy couldn't be downloaded. Try again.");
  }
}
