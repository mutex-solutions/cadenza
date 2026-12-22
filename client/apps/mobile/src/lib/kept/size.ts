// How big the file behind a signed link is, asked without fetching the file.

type Handler = ((...args: never[]) => unknown) | null;

/** The part of XMLHttpRequest the asking uses. */
interface Asking {
  readyState: number;
  status: number;
  timeout: number;
  onreadystatechange: Handler;
  onerror: Handler;
  ontimeout: Handler;
  open(method: string, url: string): void;
  setRequestHeader(name: string, value: string): void;
  getResponseHeader(name: string): string | null;
  send(): void;
  abort(): void;
}

const HEADERS_RECEIVED = 2;
const ASK_MS = 15_000;

/**
 * Asks for the file's first byte only: the answer names the whole size. The request ends as soon as the answer's
 * headers are here, so a server that ignores the range and starts on the whole file sends no more than its start.
 * Undefined when the server doesn't say.
 */
export function sizeAt(url: string, open: () => Asking = () => new XMLHttpRequest()): Promise<number | undefined> {
  return new Promise((resolve) => {
    const x = open();
    x.onreadystatechange = () => {
      if (x.readyState !== HEADERS_RECEIVED) return;
      const total = x.status === 206 ? /\/(\d+)$/.exec(x.getResponseHeader("Content-Range") ?? "")?.[1] : undefined;
      const size = total ?? (x.status === 200 ? x.getResponseHeader("Content-Length") : null);
      resolve(size && /^\d+$/.test(size) ? Number(size) : undefined);
      x.abort();
    };
    x.onerror = () => resolve(undefined);
    x.ontimeout = () => resolve(undefined);
    x.open("GET", url);
    x.timeout = ASK_MS;
    x.setRequestHeader("Range", "bytes=0-0");
    x.send();
  });
}
