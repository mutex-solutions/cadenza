// How big the file behind a signed link is, asked without fetching the file.
import { fetchFile, withTimeLimit, type FileAt } from "@cadenza/app-transport";

const ASK_MS = 15_000;

/**
 * Asks for the file's first byte only, and only at addresses ok takes: the answer names the whole size. The request ends
 * as soon as the answer's headers are here, so a server that ignores the range and starts on the whole file sends no more
 * than its start. Undefined when the server doesn't say.
 */
export async function sizeAt(url: string, ok: FileAt): Promise<number | undefined> {
  const ctl = new AbortController();
  try {
    const init: RequestInit = { headers: { Range: "bytes=0-0" }, credentials: "omit", signal: ctl.signal };
    const res = await withTimeLimit(ASK_MS, () => fetchFile(url, ok, init));
    const total = res.status === 206 ? /\/(\d+)$/.exec(res.headers.get("Content-Range") ?? "")?.[1] : undefined;
    const size = total ?? (res.status === 200 ? res.headers.get("Content-Length") : null);
    return size && /^\d+$/.test(size) ? Number(size) : undefined;
  } catch {
    return undefined;
  } finally {
    ctl.abort();
  }
}
