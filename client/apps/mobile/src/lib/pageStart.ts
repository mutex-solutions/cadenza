// The start of a web page, for its title: a page may be of any size, and the phone reads whole answers only.

type Handler = (() => unknown) | null;

/** The part of XMLHttpRequest the reading uses. */
export interface Reading {
  status: number;
  responseText: string;
  timeout: number;
  withCredentials: boolean;
  onprogress: Handler;
  onload: Handler;
  onerror: Handler;
  ontimeout: Handler;
  open(method: string, url: string): void;
  send(): void;
  abort(): void;
}

const READ_MS = 8000;
/** A title is among the first lines of a page. */
const START = 256 * 1024;

/** Up to max characters of the page at url, read without cookies; the request ends once they are here. "" when it can't be read. */
export function pageStart(
  url: string,
  max = START,
  open: () => Reading = () => new XMLHttpRequest() as unknown as Reading,
): Promise<string> {
  return new Promise((resolve) => {
    const x = open();
    const done = () => resolve(x.status === 200 ? x.responseText.slice(0, max) : "");
    x.onprogress = () => {
      if (x.responseText.length < max) return;
      done();
      x.abort();
    };
    x.onload = done;
    x.onerror = x.ontimeout = () => resolve("");
    x.open("GET", url);
    x.timeout = READ_MS;
    x.withCredentials = false;
    x.send();
  });
}
