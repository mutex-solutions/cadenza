import { PlainError } from "./apiError.ts";
import { FILE_LIMIT_MS, withTimeLimit } from "./timeLimit.ts";

/** This computer or phone itself, as an address names it once it is parsed. */
const HERE = /^(localhost\.?|.+\.localhost\.?|127\.[\d.]+|0\.0\.0\.0|\[::1?\]|\[::ffff:7f[\da-f]{2}:[\da-f]+\])$/;

/**
 * Whether url can be where the source at from keeps a file: there, or in a storage of its own at any other web address.
 * Never on this device, unless the source is too, and never on own, the server a copy goes to. A server that says where
 * its files are is asked too: fileFrom in app-state.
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

/** Whether a file may be read at an address. */
export type FileAt = (url: string) => boolean | Promise<boolean>;

/** How often a link may be sent on. */
const MAX_HOPS = 5;

/**
 * Reads a file, only from addresses that ok takes: a link that is sent on is followed on the phone where the next address
 * is one too. A browser doesn't say where a link is sent on to, so there none is followed.
 */
export async function fetchFile(
  url: string,
  ok: FileAt,
  init: RequestInit = {},
  doFetch: typeof fetch = globalThis.fetch,
): Promise<Response> {
  let at = url;
  for (let hops = 0; hops <= MAX_HOPS; hops++) {
    if (!(await ok(at))) break;
    const res = await doFetch(at, { ...init, redirect: "manual" });
    const next = res.status >= 300 && res.status < 400 ? res.headers.get("location") : null;
    if (!next && res.ok) return res;
    if (!next) throw new Error(`status ${res.status}`);
    at = new URL(next, at).href;
  }
  throw new Error("not a link of the source's");
}

/**
 * Fetches an exported copy from its link, for Save a copy. Any failure, or ten minutes without the whole file, reads the
 * same. ok: where the source that gave the link has files.
 */
export async function downloadCopy(url: string, ok: FileAt): Promise<Blob> {
  try {
    return await withTimeLimit(FILE_LIMIT_MS, async (signal) => (await fetchFile(url, ok, { signal })).blob());
  } catch {
    throw new PlainError("The copy couldn't be downloaded. Try again.");
  }
}
