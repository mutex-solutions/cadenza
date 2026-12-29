// Reads a file that fits in the app's memory. Its bytes are counted as they come in, whatever the server says of its size.
import type { fetch as phoneFetch } from "expo/fetch";
import { fetchFile, withTimeLimit, type FileAt } from "@cadenza/app-transport";

/** The part of an answer of the phone's fetch that gives its bytes as they come in. The app has no web streams. */
type Incoming = Pick<Awaited<ReturnType<typeof phoneFetch>>, "addListener" | "startStreaming">;

/** The bytes of an answer; undefined as soon as there are more than max. */
function bytesOf(res: Incoming, max: number): Promise<Uint8Array | undefined> {
  const parts: Uint8Array[] = [];
  let size = 0;
  let stop = () => {};
  const read = new Promise<Uint8Array | undefined>((resolve, reject) => {
    const take = (data: Uint8Array) => {
      size += data.byteLength;
      if (size > max) return resolve(undefined);
      parts.push(data);
    };
    const end = () => {
      if (size > max) return;
      const all = new Uint8Array(size);
      let at = 0;
      for (const part of parts) {
        all.set(part, at);
        at += part.byteLength;
      }
      resolve(all);
    };
    const heard = [
      res.addListener("didReceiveResponseData", take),
      res.addListener("didComplete", end),
      res.addListener("didFailWithError", (why) => reject(new Error(why))),
    ];
    stop = () => heard.forEach((h) => h.remove());
    res.startStreaming().then((all) => {
      if (!all) return;
      take(all);
      end();
    }, reject);
  });
  return read.finally(stop);
}

/**
 * The bytes of the file at url, read only from addresses ok takes; undefined when there are more than max, and the rest
 * is not fetched. Fails when they aren't all here after ms.
 */
export async function smallFile(url: string, ok: FileAt, max: number, ms: number): Promise<Uint8Array | undefined> {
  const ctl = new AbortController();
  try {
    return await withTimeLimit(ms, async () => {
      const res = await fetchFile(url, ok, { signal: ctl.signal, credentials: "omit" });
      if (Number(res.headers.get("content-length")) > max) return undefined;
      return bytesOf(res as unknown as Incoming, max);
    });
  } finally {
    ctl.abort();
  }
}
