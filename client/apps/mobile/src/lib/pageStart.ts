// The start of a web page, for its title: a page may be of any size.
import { fetchFile, withTimeLimit, type FileAt } from "@cadenza/app-transport";
import { arrivingText } from "./arrivingText";

const READ_MS = 30_000;
/** A title is among the first lines of a page. */
const START = 256 * 1024;

/**
 * Up to max characters of the page at url, read without cookies and only from addresses ok takes; the request ends once
 * they are here. "" when it can't be read.
 */
export async function pageStart(url: string, ok: FileAt, doFetch: typeof fetch = globalThis.fetch, max = START): Promise<string> {
  const ctl = new AbortController();
  try {
    return await withTimeLimit(READ_MS, async () => {
      const res = await fetchFile(url, ok, { signal: ctl.signal, credentials: "omit" }, doFetch);
      return (await arrivingText(res, { max })).slice(0, max);
    });
  } catch {
    return "";
  } finally {
    ctl.abort();
  }
}
