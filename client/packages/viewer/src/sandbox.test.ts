// The sandbox policy and the only link path from a webpage to the host.
import { beforeEach, describe, expect, it, vi } from "vitest";
import { WEBPAGE_CSP, renderAttachment, renderPost, sandboxSrcdoc, setLazyLoaders } from "./core.ts";
import { connectPage, sendPage } from "./page-port.ts";
import { ref } from "./test/fixtures.ts";
import { ctx, flush, installIO, options } from "./test/setup.ts";

const META = `<meta http-equiv="Content-Security-Policy" content="${WEBPAGE_CSP}">`;

beforeEach(() => installIO(true));

describe("WEBPAGE_CSP", () => {
  it("allows no network at all", () => {
    expect(WEBPAGE_CSP).toBe(
      "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:",
    );
  });
});

describe("sandboxSrcdoc", () => {
  const firstInHead = (html: string) => {
    const doc = new DOMParser().parseFromString(sandboxSrcdoc(html), "text/html");
    const first = doc.head.firstElementChild!;
    expect(first.tagName).toBe("META");
    expect(first.getAttribute("http-equiv")).toBe("Content-Security-Policy");
    expect(first.getAttribute("content")).toBe(WEBPAGE_CSP);
    return doc;
  };

  it("puts the CSP first for a full document", () => {
    const html = "<!DOCTYPE html><html><head><title>t</title><script>fetch('https://x')</script></head><body>b</body></html>";
    const out = sandboxSrcdoc(html);
    expect(out.startsWith(`<!DOCTYPE html><html><head>${META}<style></style><script>`)).toBe(true);
    const doc = firstInHead(html);
    expect(doc.title).toBe("t");
  });

  it("handles an uppercase <HEAD> with attributes", () => {
    const html = '<HTML lang="en"><HEAD lang=x><TITLE>u</TITLE></HEAD><BODY>b</BODY></HTML>';
    const doc = firstInHead(html);
    expect(doc.body.textContent).toBe("b");
    expect(doc.documentElement.getAttribute("lang")).toBe("en");
  });

  it("wraps a fragment with no html or head", () => {
    const html = "<h1>Report</h1><p>text</p>";
    const doc = firstInHead(html);
    expect(doc.body.querySelector("h1")!.textContent).toBe("Report");
  });

  it("keeps a doctype first", () => {
    const html = "<!-- built by agent -->\n<!doctype html>\n<p>x</p>";
    expect(sandboxSrcdoc(html).startsWith("<!DOCTYPE html>")).toBe(true);
    firstInHead(html);
  });

  it("leaves out what could take a closed block out of its frame, and nothing else", () => {
    const html =
      '<meta http-equiv="refresh" content="0;url=https://x.test"><base href="https://x.test" target="_top"><link rel="preconnect" href="https://x.test">' +
      '<noscript><p title="</noscript><meta http-equiv=refresh content=0>">x</p></noscript><p>Hello</p>';
    const closed = sandboxSrcdoc(html, "", true);
    expect(closed).not.toContain("x.test");
    expect(closed).not.toContain("refresh");
    expect(closed).toContain("<p>Hello</p>");
    expect(sandboxSrcdoc(html)).toContain("https://x.test");
  });

  it("connects to nobody by a hint in any page", () => {
    const html =
      '<link rel="PreConnect" href="https://a.test"><p>x</p><link rel="icon dns-prefetch" href="//b.test"><link rel="icon" href="data:,">';
    const out = sandboxSrcdoc(html);
    expect(out).not.toMatch(/[ab]\.test/);
    expect(out).toContain('rel="icon" href="data:,"');
  });

  it("never lets a page lead its frame elsewhere by itself, and keeps the rest of it", () => {
    const go = '<meta http-equiv="ReFresh" content="0;url=https://a.test">';
    const inside = `<p>in</p>${go}`.replaceAll('"', "&quot;");
    const html =
      `<head><meta charset="utf-8"><meta name="viewport" content="width=device-width">${go}</head><p>Report</p>${go}` +
      `<svg>${go}</svg><template>${go}</template><iframe srcdoc="${inside}"></iframe><script>let own = 1</script>`;
    const out = sandboxSrcdoc(html);
    expect(out).not.toMatch(/refresh|a\.test/i);
    for (const kept of ['charset="utf-8"', 'name="viewport"', "<p>Report</p>", "let own = 1"]) expect(out).toContain(kept);
    const frame = new DOMParser().parseFromString(out, "text/html").querySelector("iframe")!;
    expect(frame.getAttribute("srcdoc")).toContain("<p>in</p>");
  });

  it("can't be fooled by a <head> inside a comment", () => {
    const html = "<html><body><!-- <head> --><script>'<head>'</script></body></html>";
    const out = sandboxSrcdoc(html);
    firstInHead(html);
    expect(out).toContain("<body><!-- <head> -->");
  });

  it("puts the CSP first even when a <head> follows a comment, and ignores <header>", () => {
    firstInHead("<!-- x --><head><title>t</title></head>");
    firstInHead("<header>h</header>");
  });

  it.each([
    ["an attribute with a closing quote and script", `<html x="><script>alert(1)</script>">`],
    ["an attribute on head with a script", `<html><head x="><script>alert(1)</script>"><title>t</title></head></html>`],
    ["a tag whose attribute looks like a head", `<html data-x='<head><meta http-equiv="Content-Security-Policy" content="script-src *">'>`],
    ["an unclosed attribute before a head", `<html x="<head><script>alert(1)</script>"`],
  ])("cannot be pre-empted by %s", (_name, html) => {
    const out = sandboxSrcdoc(html);
    const doc = new DOMParser().parseFromString(out, "text/html");
    const first = doc.head.firstElementChild!;
    expect(first.tagName).toBe("META");
    expect(first.getAttribute("http-equiv")).toBe("Content-Security-Policy");
    expect(first.getAttribute("content")).toBe(WEBPAGE_CSP);
    expect([...doc.scripts].map((s) => s.textContent)).toEqual([firstInHead("").scripts[0]!.textContent]);
  });
});

describe("the reader's look", () => {
  it("is the one style right before our script, ahead of everything the page brings", () => {
    const doc = new DOMParser().parseFromString(
      sandboxSrcdoc("<head><style>body{color:red}</style></head><p>x</p>", ":root{--cz-bg:#000}"),
      "text/html",
    );
    const [meta, look, script, own] = [...doc.head.children];
    expect(meta!.tagName).toBe("META");
    expect(look!.textContent).toBe(":root{--cz-bg:#000}");
    expect(script!.tagName).toBe("SCRIPT");
    expect(own!.textContent).toBe("body{color:red}");
  });

  it("can't close its style and start a script", () => {
    const doc = new DOMParser().parseFromString(sandboxSrcdoc("<p>x</p>", "</style><script>alert(1)</script>"), "text/html");
    expect(doc.scripts).toHaveLength(1);
    expect(new DOMParser().parseFromString(doc.documentElement.outerHTML, "text/html").scripts).toHaveLength(1);
  });
});

describe("webpage links", () => {
  it("keeps nested fragment clicks local and forwards only real external clicks", () => {
    const doc = new DOMParser().parseFromString(sandboxSrcdoc('<a href="#part%202"><b>Next</b></a>'), "text/html");
    const location = { href: "about:srcdoc" };
    const send = vi.fn();
    const listen = vi.fn();
    class Channel {
      port1 = { postMessage: send };
      port2 = {};
    }
    new Function("window", "parent", "location", "MessageChannel", doc.scripts[0]!.textContent!)(
      { addEventListener: listen },
      { postMessage: vi.fn() },
      location,
      Channel,
    );
    const event = { target: doc.querySelector("b"), preventDefault: vi.fn(), isTrusted: true };
    const click = listen.mock.calls[0]![1];
    click(event);
    expect(event.preventDefault).toHaveBeenCalled();
    expect(location.href).toBe("about:srcdoc#part%202");
    doc.querySelector("a")!.setAttribute("href", "https://example.org/");
    click({ ...event, isTrusted: false });
    click({ ...event, defaultPrevented: true });
    expect(send).not.toHaveBeenCalled();
    click(event);
    expect(send).toHaveBeenCalledExactlyOnceWith("https://example.org/");
    // A link to the top of the page says only how far down that is; one made by the page's script says nothing.
    doc.querySelector("a")!.setAttribute("href", "#top");
    click({ ...event, isTrusted: false });
    expect(send).toHaveBeenCalledTimes(1);
    click(event);
    expect(send).toHaveBeenLastCalledWith({ to: 0 });
  });

  it("accepts one port from the opaque frame and opens only web URLs with user activation", () => {
    const c = ctx();
    const frame = document.createElement("iframe");
    Object.defineProperties(frame, { contentWindow: { value: window }, isConnected: { value: true } });
    const activation = { isActive: false };
    const port = { onmessage: null, close: vi.fn() } as unknown as MessagePort;
    const connect = (source: Window | null, origin: string) => {
      window.dispatchEvent(new MessageEvent("message", { source, origin, data: "cz-page-links", ports: [port] }));
    };
    const send = (data: unknown) => port.onmessage?.(new MessageEvent("message", { data }));
    Object.defineProperty(navigator, "userActivation", { value: activation, configurable: true });
    try {
      const said = vi.fn();
      const post = connectPage(c, frame, said);
      // What is sent before the frame's port is there waits for it.
      post({ css: "a" });
      Object.assign(port, { postMessage: vi.fn() });
      connect({} as Window, "null");
      connect(frame.contentWindow, "https://elsewhere.test");
      expect(port.onmessage).toBeNull();
      connect(frame.contentWindow, "null");
      send("https://example.org/");
      activation.isActive = true;
      for (const url of [null, "javascript:alert(1)", "file:///x", "data:text/html,x", "/settings", "//host"]) send(url);
      expect(c.opts.openLink).not.toHaveBeenCalled();
      send("https://example.org");
      expect(c.opts.openLink).toHaveBeenCalledExactlyOnceWith("https://example.org/");
      // Anything but a text is a report of the page: never a link, and only from a frame still in the page.
      expect(said.mock.calls).toEqual([[null]]);
      send({ want: 300, at: 600 });
      expect(said).toHaveBeenLastCalledWith({ want: 300, at: 600 });
      expect(c.opts.openLink).toHaveBeenCalledOnce();
      expect(port.postMessage).toHaveBeenCalledExactlyOnceWith({ css: "a" });
      post({ fit: false });
      expect(port.postMessage).toHaveBeenLastCalledWith({ fit: false });
    } finally {
      Reflect.deleteProperty(navigator, "userActivation");
      c.cleanups.forEach((cleanup) => cleanup());
    }
    expect(port.close).toHaveBeenCalledOnce();
  });
});

describe("webpage attachments", () => {
  it("drops a frame on a second load", async () => {
    const el = renderAttachment({ index: 0, file: ref("report.html", "text/html") }, options());
    await flush();
    const frame = el.querySelector("iframe")!;
    frame.dispatchEvent(new Event("load"));
    expect(el.querySelector("iframe")).toBe(frame);
    frame.dispatchEvent(new Event("load"));
    expect(el.querySelector("iframe")).toBeNull();
  });

  it("asks a page that loads again whether it is still there, and drops the frame of one that doesn't answer", async () => {
    const el = renderAttachment({ index: 0, file: ref("report.html", "text/html") }, options());
    await flush();
    const frame = el.querySelector("iframe")!;
    Object.defineProperty(frame, "contentWindow", { value: window });
    const port = { onmessage: null as ((e: MessageEvent) => void) | null, close: vi.fn(), postMessage: vi.fn() };
    const ports = [port as unknown as MessagePort];
    window.dispatchEvent(new MessageEvent("message", { source: window, origin: "null", data: "cz-page-links", ports }));
    vi.useFakeTimers();
    try {
      frame.dispatchEvent(new Event("load"));
      for (let turn = 0; turn < 2; turn++) {
        port.postMessage.mockReset();
        frame.dispatchEvent(new Event("load"));
        expect(port.postMessage).toHaveBeenCalledExactlyOnceWith({ here: true });
        port.onmessage!(new MessageEvent("message", { data: { here: true } }));
        vi.runAllTimers();
        expect(el.querySelector("iframe")).toBe(frame);
      }
      frame.dispatchEvent(new Event("load"));
      vi.runAllTimers();
      expect(el.querySelector("iframe")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("places unseen blocks for printing without page controls", async () => {
    installIO(false);
    const file = { ...ref("part.html", "text/html"), block: { name: "week", version: 1, data: {} } };
    const el = renderAttachment({ index: 0, file }, options());
    expect(el.querySelector("iframe")).toBeNull();
    window.dispatchEvent(new Event("beforeprint"));
    await flush();
    expect(el.querySelector("iframe")).not.toBeNull();
    expect(el.querySelector(".cz-page-line")).toBeNull();
  });

  it("sends picture bytes only to the block port", async () => {
    const picture = ref("photo.png", "image/webp");
    const file = { ...ref("part.html", "text/html"), block: { name: "week", version: 1, data: {}, pictures: [picture] } };
    const read = vi.fn(async () => new Response("image", { headers: { "Content-Type": "image/webp" } }));
    vi.stubGlobal("fetch", read);
    try {
      const el = renderAttachment({ index: 0, file }, options());
      await flush();
      const frame = el.querySelector("iframe")!;
      const postMessage = vi.fn();
      Object.defineProperty(frame, "contentWindow", { value: window });
      window.dispatchEvent(
        new MessageEvent("message", {
          source: window,
          origin: "null",
          data: "cz-page-links",
          ports: [{ postMessage, close: vi.fn() } as unknown as MessagePort],
        }),
      );
      await flush();
      expect(postMessage).toHaveBeenCalledWith({ pictures: [{ name: picture.name, sha256: picture.sha256, blob: expect.anything() }] });
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("takes what the host has not saved yet from the host", async () => {
    const own = new Blob(["<b>Mine</b>"]);
    const resolveFile = vi.fn(() => Promise.reject(new Error("not saved")));
    const opts = { ...options(), resolveFile, localFile: () => own };
    const el = renderAttachment({ index: 0, file: ref("page.html", "text/html") }, opts);
    await vi.waitFor(() => expect(el.querySelector("iframe")?.getAttribute("srcdoc")).toContain("<b>Mine</b>"));
    const picture = ref("photo.png", "image/webp");
    const block = { name: "week", version: 1, data: {}, pictures: [picture] };
    const filled = renderAttachment({ index: 0, file: { ...ref("part.html", "text/html"), block } }, opts);
    await vi.waitFor(() => expect(filled.querySelector("iframe")).not.toBeNull());
    const postMessage = vi.fn();
    Object.defineProperty(filled.querySelector("iframe"), "contentWindow", { value: window });
    const ports = [{ postMessage, close: vi.fn() } as unknown as MessagePort];
    window.dispatchEvent(new MessageEvent("message", { source: window, origin: "null", data: "cz-page-links", ports }));
    await vi.waitFor(() =>
      expect(postMessage).toHaveBeenCalledWith({ pictures: [{ name: picture.name, sha256: picture.sha256, blob: own }] }),
    );
    expect(resolveFile).not.toHaveBeenCalled();
  });

  it("previews unsaved blocks without asking the file store", async () => {
    const file = ref("preview.html", "text/html");
    const o = options({ inlineHtml: { [file.sha256]: "<p>Draft</p>" } });
    const el = renderAttachment({ index: 0, file }, o);
    await flush();
    expect(o.resolveFile).not.toHaveBeenCalled();
    expect(el.querySelector("iframe")?.srcdoc).toContain("Draft");
  });

  it("render in a locked sandboxed iframe via srcdoc", async () => {
    const o = options();
    const f = ref("./report.html", "text/html");
    const el = renderAttachment({ index: 0, file: f }, o);
    await flush();
    await flush();
    const frame = el.querySelector("iframe")!;
    expect(frame).not.toBeNull();
    expect(frame.getAttribute("sandbox")).toBe("allow-scripts");
    expect(frame.getAttribute("sandbox")).not.toContain("allow-same-origin");
    expect(frame.getAttribute("referrerpolicy")).toBe("no-referrer");
    expect(frame.hasAttribute("src")).toBe(false);
    expect(frame.getAttribute("title")).toBe("report.html");
    expect(frame.getAttribute("srcdoc")!.startsWith(`<html><head>${META}<style></style><script>`)).toBe(true);
    expect(frame.getAttribute("srcdoc")).toContain("<body>hi</body>");
    expect(o.fetchText).toHaveBeenCalledWith(`https://files.test/${f.sha256}`, expect.any(AbortSignal));
  });

  it("without the part that follows it, a page is shown at once, at a fixed height, with Full screen", async () => {
    const el = renderAttachment({ index: 0, file: ref("./report.html", "text/html") }, options());
    await flush();
    await flush();
    expect(el.querySelector(".cz-page")!.classList.contains("cz-measuring")).toBe(false);
    expect(el.querySelector(".cz-loading")).toBeNull();
    expect(el.querySelector<HTMLElement>(".cz-page")!.style.getPropertyValue("--cz-page-h")).toBe("");
    expect(el.querySelector<HTMLElement>(".cz-page-line")!.hidden).toBe(false);
    expect(el.querySelector(".cz-fullscreen-btn")!.textContent).toBe("Full screen");
  });

  it("with it, a page starts with the reader's look and is followed from the frame's reports", async () => {
    const never = () => Promise.reject(new Error("not here"));
    setLazyLoaders({ chart: never, diagram: never, inpage: () => import("./lazy/inpage.ts") });
    try {
      const f = ref("./report.html", "text/html");
      const el = renderAttachment({ index: 0, file: f }, options());
      document.body.append(el);
      // The part is loaded on use: the frame is there when it has come, however busy the machine is.
      const frame = await vi.waitFor(() => {
        const found = el.querySelector("iframe");
        if (!found) throw new Error("no frame yet");
        return found;
      });
      const doc = new DOMParser().parseFromString(frame.getAttribute("srcdoc")!, "text/html");
      expect(doc.head.children[1]!.textContent).toMatch(/^:where\(:root\)\{--cz-bg:/);
      expect(el.querySelector(".cz-page")!.classList.contains("cz-measuring")).toBe(true);
      expect(el.querySelector<HTMLElement>(".cz-page-line")!.hidden).toBe(true);
      // The frame's port: what our script reports reaches the page's height.
      const port = { onmessage: null as ((e: MessageEvent) => void) | null, close: vi.fn(), postMessage: vi.fn() };
      Object.defineProperty(frame, "contentWindow", { value: window });
      window.dispatchEvent(
        new MessageEvent("message", { source: window, origin: "null", data: "cz-page-links", ports: [port as unknown as MessagePort] }),
      );
      port.onmessage!(new MessageEvent("message", { data: { want: 1200, at: 0, wide: false } }));
      expect(el.querySelector<HTMLElement>(".cz-page")!.style.getPropertyValue("--cz-page-h")).toBe("1200px");
      expect(port.postMessage).toHaveBeenLastCalledWith({ at: 1200 });
      el.remove();
    } finally {
      setLazyLoaders({ chart: never, diagram: never, inpage: never });
    }
  });

  it("draw no page and listen to nothing when the post was closed while its file was on the way", async () => {
    const never = () => Promise.reject(new Error("not here"));
    setLazyLoaders({ chart: never, diagram: never, inpage: () => import("./lazy/inpage.ts") });
    try {
      const root = document.createElement("div");
      document.body.append(root);
      let arrive!: (text: string) => void;
      const fetchText = vi.fn(() => new Promise<string>((done) => (arrive = done)));
      const viewer = renderPost(root, [{ index: 0, file: ref("./report.html", "text/html") }], options({ fetchText }));
      await flush();
      expect(fetchText).toHaveBeenCalledOnce();
      viewer.destroy();
      const listens = vi.spyOn(window, "addEventListener");
      arrive("<p>Report</p>");
      await flush();
      await flush();
      expect(listens.mock.calls.map(([name]) => name)).not.toContain("cz-look");
      expect(root.querySelector("iframe")).toBeNull();
      listens.mockRestore();
    } finally {
      setLazyLoaders({ chart: never, diagram: never, inpage: never });
    }
  });

  it("load the host's frame page instead of a srcdoc when the host names one", async () => {
    const el = renderAttachment({ index: 0, file: ref("./report.html", "text/html") }, options({ pageFrame: "/page-frame.html" }));
    await flush();
    await flush();
    const frame = el.querySelector("iframe")!;
    expect(frame.getAttribute("sandbox")).toBe("allow-scripts");
    expect(frame.getAttribute("src")).toBe("/page-frame.html");
    expect(frame.hasAttribute("srcdoc")).toBe(false);
  });

  it("hand the page once, and only to the frame that says it is ready", () => {
    const c = ctx();
    const frame = document.createElement("iframe");
    const inner = { postMessage: vi.fn() };
    Object.defineProperty(frame, "contentWindow", { value: inner });
    const say = (source: unknown, origin: string, data: unknown) =>
      window.dispatchEvent(new MessageEvent("message", { source: source as Window, origin, data }));
    sendPage(c, frame, "<p>page</p>");
    say({}, "null", "cz-page-ready");
    say(inner, location.origin, "cz-page-ready");
    say(inner, "null", "cz-page-links");
    expect(inner.postMessage).not.toHaveBeenCalled();
    say(inner, "null", "cz-page-ready");
    say(inner, "null", "cz-page-ready");
    expect(inner.postMessage).toHaveBeenCalledExactlyOnceWith("<p>page</p>", "*");
    c.cleanups.forEach((cleanup) => cleanup());
  });

  it("stop waiting for the frame when the reader leaves", () => {
    const c = ctx();
    const frame = document.createElement("iframe");
    const inner = { postMessage: vi.fn() };
    Object.defineProperty(frame, "contentWindow", { value: inner });
    sendPage(c, frame, "<p>page</p>");
    c.cleanups.forEach((cleanup) => cleanup());
    window.dispatchEvent(new MessageEvent("message", { source: inner as unknown as Window, origin: "null", data: "cz-page-ready" }));
    expect(inner.postMessage).not.toHaveBeenCalled();
  });

  it("say so in place of a page that reads differently each time", async () => {
    const read = DOMParser.prototype.parseFromString;
    const parser = vi.spyOn(DOMParser.prototype, "parseFromString").mockImplementation(function (this: DOMParser, html, type) {
      const doc = read.call(this, html, type);
      doc.body.append(Object.assign(doc.createElement("link"), { rel: "preconnect" }));
      return doc;
    });
    try {
      const el = renderAttachment({ index: 0, file: ref("report.html", "text/html") }, options());
      await flush();
      await flush();
      expect(el.querySelector("iframe")).toBeNull();
      expect(el.querySelector(".cz-unavailable")!.textContent).toMatch(/^Can't load this page/);
    } finally {
      parser.mockRestore();
    }
  });

  it("show 'unavailable' when the page can't be fetched", async () => {
    const el = renderAttachment(
      { index: 0, file: ref("./r.html", "text/html") },
      options({ fetchText: async () => Promise.reject(new Error("x")) }),
    );
    await flush();
    await flush();
    expect(el.querySelector("iframe")).toBeNull();
    expect(el.querySelector(".cz-unavailable")!.textContent).toMatch(/Can't load this page/);
  });
});

it.each([true, false])("keeps nested content without connection hints (static: %s)", (still) => {
  const hint = '<link rel="preconnect">';
  const html = `<div><template shadowrootmode="open">${hint}Title</template></div><iframe srcdoc='${hint}Body'></iframe><noscript>Fallback</noscript>`;
  const out = sandboxSrcdoc(html, "", still);
  expect(out).not.toContain("preconnect");
  expect(out).not.toContain("Fallback");
  expect(out).toContain("Title");
  expect(out).toContain("Body");
});
