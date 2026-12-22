// Keep agent pages in an opaque frame. A srcdoc inherits the host CSP, so a host that pins its scripts gives the page its own frame document.
import { isWebUrl, openLink } from "./dom.ts";
import type { Ctx } from "./types.ts";

export const WEBPAGE_CSP =
  "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:";

// Run before any page code so only this handler holds the sending port. A bare # in a srcdoc would resolve against the host URL.
const LINK_SCRIPT = `(() => {
  if (parent === window) return;
  const {port1, port2} = new MessageChannel();
  const send = port1.postMessage.bind(port1);
  parent.postMessage("cz-page-links", "*", [port2]);
  window.addEventListener("click", event => {
    if (event.defaultPrevented) return;
    const link = event.target.closest?.("a[href],area[href]");
    if (!link) return;
    event.preventDefault();
    const href = link.getAttribute("href").trim();
    if (href.startsWith("#")) location.href = location.href.split("#")[0] + href;
    else if (event.isTrusted) send(href);
  });
})();`;

/** Parse before prepending the policy so a comment or quoted attribute cannot swallow it. */
export function sandboxSrcdoc(html: string): string {
  const doc = new DOMParser().parseFromString(html, "text/html");
  const meta = doc.createElement("meta");
  meta.setAttribute("http-equiv", "Content-Security-Policy");
  meta.setAttribute("content", WEBPAGE_CSP);
  const script = doc.createElement("script");
  script.textContent = LINK_SCRIPT;
  doc.head.prepend(meta, script);
  const doctype = doc.doctype ? "<!DOCTYPE html>" : "";
  return doctype + doc.documentElement.outerHTML;
}

/** Hand the page to the host's empty frame document, once, when that document says it is ready. */
export function sendPage(ctx: Ctx, frame: HTMLIFrameElement, html: string): void {
  const host = ctx.doc.defaultView;
  if (!host) return;
  const ready = (event: MessageEvent) => {
    if (event.origin !== "null" || !event.source || event.source !== frame.contentWindow || event.data !== "cz-page-ready") return;
    host.removeEventListener("message", ready);
    // An opaque origin can only be addressed with "*"; the source check above names the frame.
    frame.contentWindow.postMessage(html, "*");
  };
  host.addEventListener("message", ready);
  ctx.cleanups.push(() => host.removeEventListener("message", ready));
}

/** Accept one port from this frame, never an open request on the public message listener. */
export function connectPageLinks(ctx: Ctx, frame: HTMLIFrameElement): void {
  const host = ctx.doc.defaultView;
  if (!host) return;
  let port: MessagePort | undefined;
  const connect = (event: MessageEvent) => {
    if (event.origin !== "null" || !event.source || event.source !== frame.contentWindow || event.data !== "cz-page-links") return;
    port = event.ports[0];
    if (!port) return;
    host.removeEventListener("message", connect);
    port.onmessage = ({ data }: MessageEvent<unknown>) => {
      if (frame.isConnected && host.navigator.userActivation?.isActive && isWebUrl(data)) openLink(ctx, new URL(data).href);
    };
  };
  host.addEventListener("message", connect);
  ctx.cleanups.push(() => {
    host.removeEventListener("message", connect);
    port?.close();
  });
}
