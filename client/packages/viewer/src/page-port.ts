// The two ways between the app and the frame of an agent's page: the page's text goes in once, and one closed port
// carries the links the reader taps and what our script reports.
import { isWebUrl, openLink } from "./dom.ts";
import type { Ctx } from "./types.ts";

/** How long a page may take to say that it is still there (ms); a busy one is slow to. */
const STILL_THERE = 5000;
/** Asks the page in a frame whether it is still there, and calls back when it isn't. */
const askers = new WeakMap<HTMLIFrameElement, (gone: () => void) => void>();

/**
 * Takes out a frame whose page left: a second load after the page itself, not counting the empty frame document it may be
 * written into. WebKit says "load" also when a page only goes to a place in itself (#tab), so one with our script is asked.
 */
export function onePage(frame: HTMLIFrameElement) {
  const again = () => {
    const ask = askers.get(frame);
    if (ask) ask(() => frame.remove());
    else frame.remove();
  };
  frame.addEventListener("load", () => frame.addEventListener("load", again), { once: true });
}

/** Hand the page to the host's empty frame document, once, when that document says it is ready. */
export function sendPage(ctx: Ctx, frame: HTMLIFrameElement, html: string): void {
  const host = ctx.doc.defaultView;
  if (!host) return;
  const ready = (event: MessageEvent) => {
    if (event.origin !== "null" || !event.source || event.source !== frame.contentWindow || event.data !== "cz-page-ready") return;
    host.removeEventListener("message", ready);
    // An opaque origin can only be addressed with "*"; the source check above names the frame.
    onePage(frame);
    frame.contentWindow.postMessage(html, "*");
  };
  host.addEventListener("message", ready);
  ctx.cleanups.push(() => host.removeEventListener("message", ready));
}

/**
 * Accept one port from this frame, never an open request on the public message listener. A text on it is a link the
 * reader tapped; anything else is what our script reports of the page (`say`). Returns the way to send to that script;
 * what is sent before the port is there goes out when it comes.
 */
export function connectPage(ctx: Ctx, frame: HTMLIFrameElement, say?: (data: unknown) => void): (message: object) => void {
  const host = ctx.doc.defaultView;
  if (!host) return () => undefined;
  let port: MessagePort | undefined;
  let waiting: object[] = [];
  let timer: ReturnType<typeof setTimeout> | undefined;
  const connect = (event: MessageEvent) => {
    if (event.origin !== "null" || !event.source || event.source !== frame.contentWindow || event.data !== "cz-page-links") return;
    port = event.ports[0];
    if (!port) return;
    host.removeEventListener("message", connect);
    askers.set(frame, (gone) => {
      clearTimeout(timer);
      timer = setTimeout(gone, STILL_THERE);
      port?.postMessage({ here: true });
    });
    port.onmessage = ({ data }: MessageEvent<unknown>) => {
      if (typeof data === "object" && data && "here" in data) return clearTimeout(timer);
      if (typeof data !== "string") {
        if (frame.isConnected) say?.(data);
        return;
      }
      if (frame.isConnected && host.navigator.userActivation?.isActive && isWebUrl(data)) openLink(ctx, new URL(data).href);
    };
    for (const message of waiting) port.postMessage(message);
    waiting = [];
  };
  host.addEventListener("message", connect);
  ctx.cleanups.push(() => {
    host.removeEventListener("message", connect);
    clearTimeout(timer);
    port?.close();
  });
  return (message) => {
    if (port) port.postMessage(message);
    else waiting = [...waiting.slice(-8), message];
  };
}
