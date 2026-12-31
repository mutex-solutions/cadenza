import { PlainError, unreachable } from "./apiError.ts";
import { discard } from "./discard.ts";
import { FILE_LIMIT_MS, withTimeLimit } from "./timeLimit.ts";

/** This computer or phone itself, as an address names it once it is parsed: 127.* and 0.*, also written as an IPv6 one. */
const HERE = /^(localhost\.?|.+\.localhost\.?|(127|0)\.[\d.]+|\[::1?\]|\[::(ffff:)?(7f[\da-f]{2}|[\da-f]{1,2}):[\da-f]+\])$/;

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

/** Whether url is a web address, and not one of this device. */
export const elsewhere = (url: string): boolean => fileLinkOk(url, "https://elsewhere.invalid");

/** Whether a file may be read at an address. */
export type FileAt = (url: string) => boolean | Promise<boolean>;

/** How often a link may be sent on. */
const MAX_HOPS = 5;

/** Asks for a link and goes where it is sent on to, as long as ok takes each address; undefined when it doesn't. */
async function follow(
  url: string,
  ok: FileAt,
  init: RequestInit,
  doFetch: typeof fetch,
): Promise<{ at: string; res: Response } | undefined> {
  let at = url;
  for (let hops = 0; hops <= MAX_HOPS; hops++) {
    if (!(await ok(at))) return undefined;
    const res = await doFetch(at, { ...init, redirect: "manual" });
    const next = res.status >= 300 && res.status < 400 ? res.headers.get("location") : null;
    if (!next) return { at, res };
    discard(res);
    at = new URL(next, at).href;
  }
  return undefined;
}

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
  const got = await follow(url, ok, init, doFetch);
  if (!got) throw new Error("not a link of the source's");
  if (!got.res.ok) {
    discard(got.res);
    throw new Error(`status ${got.res.status}`);
  }
  return got.res;
}

/** How long the servers have to say where a file is. */
const ADDRESS_LIMIT_MS = 30_000;

/**
 * Where the file at url is in the end, for what follows a link by itself: a download of the phone's system, a picture on
 * screen. Undefined when ok doesn't take an address on the way. Only the first byte is asked for; whether there is a file
 * shows when it is fetched. Fails as unreachable without an answer.
 */
export async function fileAddress(url: string, ok: FileAt, doFetch: typeof fetch = globalThis.fetch): Promise<string | undefined> {
  const ctl = new AbortController();
  const init: RequestInit = { headers: { Range: "bytes=0-0" }, credentials: "omit", signal: ctl.signal };
  try {
    return (await withTimeLimit(ADDRESS_LIMIT_MS, () => follow(url, ok, init, doFetch)))?.at;
  } catch {
    throw unreachable();
  } finally {
    // A server that ignores the range would send the whole file.
    ctl.abort();
  }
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
