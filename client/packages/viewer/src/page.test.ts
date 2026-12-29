import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderPost } from "./core.ts";
import { RECENT_KEY, parseRecent } from "@cadenza/app-state";
import { bootPage, ownSizes, rememberPage, watchPage } from "./page.ts";
import { setLazyLoaders } from "./lazy.ts";
import { openPages } from "./lazy/pages.ts";
import { pagedView } from "./test/fixtures.ts";
import { file, installPictures } from "./test/pictures.ts";
import { flush, installIO, options } from "./test/setup.ts";

function page(post: unknown): void {
  document.body.innerHTML =
    `<div id="cz-view" data-base="/p/abc" hidden></div>` +
    `<script type="application/json" id="cz-post">${JSON.stringify(post)}</script>` +
    `<div id="cz-fallback"><p>fallback</p></div>`;
}

const metrics = {
  index: 0,
  template: "data-report",
  data: {
    template: "data-report",
    slots: [{ name: "numbers", block: "metrics", label: "Numbers", value: [{ label: "Signups", value: 1234, unit: "users" }] }],
  },
};

describe("pictures the server drew", () => {
  it("are drawn in their own size once they are there, also those that came before the script", () => {
    document.body.innerHTML = `<main><section class="summary"><img width="300" height="200"><img width="300" height="200"></section></main>`;
    const [here, late] = [...document.querySelectorAll("img")] as [HTMLImageElement, HTMLImageElement];
    for (const [img, width] of [
      [here, 60],
      [late, 0],
    ] as const) {
      Object.defineProperty(img, "complete", { value: width > 0 });
      Object.defineProperty(img, "naturalWidth", { value: width });
    }
    ownSizes(document);
    const sides = () => [here, late].map((i) => [i.getAttribute("width"), i.getAttribute("height")]);
    expect(sides()).toEqual([
      [null, null],
      ["300", "200"],
    ]);
    late.dispatchEvent(new Event("load"));
    expect(sides()[1]).toEqual([null, null]);
  });
});

describe("bootPage", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
  });

  it("draws the page's attachments with the viewer and drops the fallback", () => {
    page([metrics]);
    expect(bootPage(document, renderPost)).toBe(true);
    const box = document.getElementById("cz-view")!;
    expect(box.hidden).toBe(false);
    expect(box.querySelector(".cz-metrics")?.textContent).toContain("1,234 users");
    expect(document.getElementById("cz-fallback")).toBeNull();
  });

  it("opens a picture over the page, which Back closes, and offers no comment nobody would get", async () => {
    installPictures();
    page([{ index: 0, file: file("a.png") }]);
    bootPage(document, renderPost);
    await flush();
    const push = vi.spyOn(history, "pushState");
    document.querySelector<HTMLElement>('[aria-label="Open picture: a.png"]')!.click();
    await flush();
    const dialog = document.querySelector("[role=dialog]")!;
    expect(dialog.getAttribute("aria-label")).toContain("a.png");
    expect(push).toHaveBeenCalledTimes(1);
    const names = [...dialog.querySelectorAll("button")]
      .filter((b) => !b.closest("[hidden]"))
      .map((b) => b.getAttribute("aria-label") ?? b.textContent);
    expect(names).toContain("Download picture");
    expect(names).not.toContain("Comment");
    history.back();
    await flush();
    expect(document.querySelector("[role=dialog]")).toBeNull();
    vi.restoreAllMocks();
  });

  it("has its parts right under the title, with no heading level left out", () => {
    const slots = [
      { name: "numbers", block: "metrics", label: "Numbers", value: [] },
      { name: "ways", block: "choices", label: "Ways", value: [{ title: "A" }] },
    ];
    page([{ index: 0, template: "t", data: { template: "t", slots } }]);
    bootPage(document, renderPost);
    const levels = [...document.querySelectorAll("#cz-view :is(h2,h3,h4)")].map(
      (el) => `${el.textContent} ${el.getAttribute("aria-level") ?? el.tagName.slice(1)}`,
    );
    expect(levels).toEqual(["Numbers 2", "Ways 2", "A 3"]);
  });

  it("has them so also beside an attachment with pages, whose parts stay under their page", async () => {
    setLazyLoaders({ chart: () => Promise.reject(), diagram: () => Promise.reject(), pages: async () => ({ openPages }) });
    const ways = { block: "choices", value: [{ title: "A" }] };
    const slots = [
      { name: "ways", label: "Ways", heading: "Ways", ...ways },
      { name: "more", label: "More", ...ways },
    ];
    const pages = [{ id: "plan", title: "Plan", slots: ["ways", "more"] }];
    page([
      { index: 0, template: "t", data: { template: "t", slots: [{ name: "n", block: "metrics", label: "Numbers", value: [] }] } },
      { index: 1, template: "@pages", data: { template: "@pages", slots, pages } },
    ]);
    bootPage(document, renderPost);
    await new Promise((r) => setTimeout(r, 0));
    const levels = [...document.querySelectorAll("#cz-view :is(h2,h3,h4)")]
      .map((el) => `${el.textContent} ${el.getAttribute("aria-level") ?? el.tagName.slice(1)}`)
      .filter((line) => !line.startsWith("Contents"));
    expect(levels).toEqual(["Numbers 2", "Plan 2", "Ways 3", "A 4", "A 3"]);
  });

  it("resolves files under the page's own path", async () => {
    page([{ index: 0, file: { sha256: "ab/c", name: "a.png", type: "image/png", size: 1 } }]);
    const spy = vi.fn(renderPost);
    bootPage(document, spy);
    const opts = spy.mock.calls[0]![2];
    await expect(opts.resolveFile("ab/c")).resolves.toBe("/p/abc/files/ab%2Fc");
    // A copy's page changes with the device's light and dark.
    expect(opts.followsLook).toBe(true);
  });

  it("shows a copy with pages as pages, on the page its address names", async () => {
    setLazyLoaders({ chart: () => Promise.reject(), diagram: () => Promise.reject(), pages: async () => ({ openPages }) });
    history.replaceState(null, "", "/p/abc#plan");
    page([{ index: 0, template: "@pages", data: pagedView }]);
    expect(bootPage(document, renderPost)).toBe(true);
    await new Promise((r) => setTimeout(r, 0));
    const open = () => [...document.querySelectorAll<HTMLElement>(".cz-page")].filter((p) => !p.hidden).map((p) => p.dataset.page);
    expect(open()).toEqual(["plan"]);
    document.querySelector<HTMLElement>('.cz-attachment button[aria-label="Next page"]')!.click();
    expect(location.hash).toBe("#sharing");
    history.replaceState(null, "", "/");
  });

  it("says when the page an address names is not in the copy", async () => {
    setLazyLoaders({ chart: () => Promise.reject(), diagram: () => Promise.reject(), pages: async () => ({ openPages }) });
    history.replaceState(null, "", "/p/abc#gone");
    page([{ index: 0, template: "@pages", data: pagedView }]);
    bootPage(document, renderPost);
    await new Promise((r) => setTimeout(r, 0));
    expect(document.querySelector(".cz-page-note:not([hidden])")?.textContent).toBe("Page not in this copy.");
    history.replaceState(null, "", "/");
  });

  it("keeps the fallback when the data can't be drawn", () => {
    page([metrics]);
    document.getElementById("cz-post")!.textContent = "{not json";
    expect(bootPage(document, renderPost)).toBe(false);
    expect(document.getElementById("cz-fallback")).not.toBeNull();
    expect(document.getElementById("cz-view")!.hidden).toBe(true);
  });

  it("does nothing on a page without a post", () => {
    document.body.innerHTML = "<p>Sign in</p>";
    expect(bootPage(document, renderPost)).toBe(false);
  });
});

// The page's policy runs no scripts of an agent's web page, here or at /s/.
describe("a web page on a copy's page", () => {
  const still = "Parts of this page work only in Cadenza.";
  const file = { sha256: "f".repeat(64), name: "report.html", type: "text/html", size: 1 };
  const draw = async (html: string, post: unknown = [{ index: 0, file }]) => {
    installIO(true);
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(html)),
    );
    page(post);
    bootPage(document, renderPost);
    await flush();
    await flush();
    expect(document.querySelector("iframe")).not.toBeNull();
    return [...document.querySelectorAll(".cz-webpage .cz-note")].map((n) => n.textContent);
  };
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    ["an inline script", "<button>Go</button><script>go()</script>"],
    ["a module", '<script type="module">go()</script>'],
    ["a script with its type", '<script type="Text/JavaScript">go()</script>'],
    ["a handler on a button", '<button onclick="go()">Go</button>'],
  ])("says that buttons work only in Cadenza for %s", async (_what, html) => {
    expect(await draw(html)).toEqual([still]);
    expect(document.querySelector(".cz-webpage .cz-note")?.getAttribute("lang")).toBe("en");
  });

  it("says so in a template's part too", async () => {
    const slots = [{ name: "demo", block: "webpage", label: "Demo", value: { file } }];
    expect(await draw("<script>go()</script>", [{ index: 0, template: "t", data: { template: "t", slots } }])).toEqual([still]);
  });

  it.each([
    ["no script", "<h1>Report</h1><p>Only text</p>"],
    ["a script only in its words", "<pre>&lt;script&gt;go()&lt;/script&gt; onclick</pre><!-- <script>go()</script> -->"],
    ["data in a script element", '<script type="application/json">{"a":1}</script>'],
    ["an empty script", "<script> </script>"],
    ["a script from elsewhere, which Cadenza doesn't load either", '<script src="https://cdn.test/a.js"></script>'],
    ["an attribute that only starts like a handler", '<p one="1">Hi</p>'],
  ])("says nothing for a page with %s", async (_what, html) => {
    expect(await draw(html)).toEqual([]);
  });

  it("says nothing in the apps, where the scripts run", async () => {
    const el = document.createElement("div");
    installIO(true);
    renderPost(el, [{ index: 0, file }], options({ fetchText: async () => "<script>go()</script>" }));
    await flush();
    await flush();
    expect(el.querySelector("iframe")).not.toBeNull();
    expect(el.textContent).not.toContain(still);
  });
});

/** A fake event stream the test pushes changes into. */
function fakeStream() {
  const listeners: [string, (e: MessageEvent) => void][] = [];
  const s = {
    url: "",
    closed: false,
    readyState: 1,
    addEventListener: (type: string, l: (e: MessageEvent) => void) => listeners.push([type, l]),
    close: () => {
      s.closed = true;
    },
    push: (data: unknown, type = "change", lastEventId = "") =>
      listeners.forEach(([t, l]) => t === type && l({ data: JSON.stringify(data), lastEventId } as MessageEvent)),
    /** The connection is lost; the browser gives up when the next one gets an error for an answer. */
    fail: (gaveUp: boolean) => {
      s.readyState = gaveUp ? 2 : 0;
      s.push(undefined, "error");
    },
  };
  return s;
}

describe("watchPage", () => {
  beforeEach(() => {
    document.body.innerHTML =
      `<main><h1>Plan</h1><div id="cz-view" data-base="/s/abc" data-copy="c_1"></div>` +
      `<div id="cz-fallback"><p>secret plan</p></div></main>`;
  });

  it("drops the copy when its sender takes it back", () => {
    const s = fakeStream();
    watchPage(
      document,
      (url) => {
        s.url = url;
        return s;
      },
      vi.fn(),
    );
    expect(s.url).toBe("/api/v1/events/stream");
    s.push({ kind: "copy.taken_back", ref: "c_other" });
    s.push({ kind: "copy.shared", ref: "c_1" });
    expect(document.body.textContent).toContain("secret plan");
    s.push({ kind: "copy.taken_back", ref: "c_1" });
    expect(document.body.textContent).not.toContain("secret plan");
    expect(document.querySelector("h1")?.textContent).toBe("This was taken back");
    expect(s.closed).toBe(true);
  });

  it("drops the copy and loads the page again when an admin takes it down", () => {
    const s = fakeStream();
    const reload = vi.fn();
    watchPage(document, () => s, reload);
    s.push({ kind: "shared.changed", ref: "c_other" });
    expect(reload).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain("secret plan");
    s.push({ kind: "shared.changed", ref: "c_1" });
    expect(document.body.textContent).not.toContain("secret plan");
    expect(document.body.textContent).not.toContain("took it back");
    expect(reload).toHaveBeenCalledTimes(1);
    expect(s.closed).toBe(true);
  });

  it("hears what changed since the server drew the page, not only since it listens", () => {
    document.getElementById("cz-view")!.dataset.after = "41";
    let url = "";
    watchPage(document, (u) => ((url = u), fakeStream()), vi.fn());
    expect(url).toBe("/api/v1/events/stream?after=41");
  });

  it("loads the page again when the server can't say what changed since", () => {
    const s = fakeStream();
    const reload = vi.fn();
    watchPage(document, () => s, reload);
    s.push({ ready: true }, "ready");
    expect(reload).not.toHaveBeenCalled();
    s.push({ reset: true }, "reset");
    expect(reload).toHaveBeenCalledTimes(1);
    expect(s.closed).toBe(true);
  });

  describe("when the browser gives up on the connection", () => {
    beforeEach(() => void vi.useFakeTimers());
    afterEach(() => void vi.useRealTimers());

    const watched = () => {
      document.getElementById("cz-view")!.dataset.after = "41";
      const streams: ReturnType<typeof fakeStream>[] = [];
      const reload = vi.fn();
      watchPage(
        document,
        (url) => {
          const s = fakeStream();
          s.url = url;
          streams.push(s);
          return s;
        },
        reload,
      );
      return { streams, reload };
    };

    it("connects again and hears what it missed", () => {
      const { streams, reload } = watched();
      streams[0]!.push({ kind: "copy.shared", ref: "c_other" }, "change", "57");
      streams[0]!.fail(true);
      expect(streams).toHaveLength(1);
      vi.advanceTimersByTime(5_000);
      expect(streams.map((s) => s.url)).toEqual(["/api/v1/events/stream?after=41", "/api/v1/events/stream?after=57"]);
      streams[1]!.push({ kind: "shared.changed", ref: "c_1" }, "change", "60");
      expect(document.body.textContent).not.toContain("secret plan");
      expect(reload).toHaveBeenCalledTimes(1);
    });

    it("asks from where the page was drawn, or the stream began, when nothing was heard since", () => {
      const { streams } = watched();
      streams[0]!.fail(true);
      vi.advanceTimersByTime(5_000);
      expect(streams[1]!.url).toBe("/api/v1/events/stream?after=41");
      streams[1]!.push({ ready: true }, "ready", "70");
      streams[1]!.fail(true);
      vi.advanceTimersByTime(60_000);
      expect(streams[2]!.url).toBe("/api/v1/events/stream?after=70");
    });

    it("leaves a connection alone that the browser opens again itself", () => {
      const { streams } = watched();
      streams[0]!.fail(false);
      vi.advanceTimersByTime(600_000);
      expect(streams).toHaveLength(1);
    });

    it("waits longer each time, at most a minute, and starts over once it is connected", () => {
      const { streams } = watched();
      for (const wait of [5, 10, 20, 40, 60, 60]) {
        const before = streams.length;
        streams.at(-1)!.fail(true);
        vi.advanceTimersByTime(wait * 1000 - 1);
        expect(streams).toHaveLength(before);
        vi.advanceTimersByTime(1);
        expect(streams).toHaveLength(before + 1);
      }
      streams.at(-1)!.push(undefined, "open");
      const before = streams.length;
      streams.at(-1)!.fail(true);
      vi.advanceTimersByTime(5_000);
      expect(streams).toHaveLength(before + 1);
    });
  });

  it("follows nothing on a public page", () => {
    document.getElementById("cz-view")!.removeAttribute("data-copy");
    const open = vi.fn();
    watchPage(document, open, vi.fn());
    expect(open).not.toHaveBeenCalled();
  });
});

describe("rememberPage", () => {
  const store = () => {
    const m = new Map<string, string>();
    return { m, getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
  };
  it("keeps a public or shared page in Recently viewed, newest first", () => {
    document.body.innerHTML = "<main><header><h1> Release notes </h1></header></main>";
    const s = store();
    rememberPage(document, "https://c.example.com/s/xyz", s, 1);
    rememberPage(document, "https://c.example.com/p/abc?x=1", s, 2);
    expect(parseRecent(s.m.get(RECENT_KEY) ?? null)).toEqual([
      { url: "https://c.example.com/p/abc", kind: "public", title: "Release notes", where: "c.example.com", openedAt: 2 },
      { url: "https://c.example.com/s/xyz", kind: "shared", title: "Release notes", where: "c.example.com", openedAt: 1 },
    ]);
  });
  it("keeps nothing for other pages or when storage refuses", () => {
    const s = store();
    rememberPage(document, "https://c.example.com/invites/abc", s);
    expect(s.m.size).toBe(0);
    const full = {
      getItem: () => null,
      setItem: () => {
        throw new Error("full");
      },
    };
    expect(() => rememberPage(document, "https://c.example.com/p/abc", full)).not.toThrow();
  });
});

it.each(['<span data-cz-block="abc">Fields</span>', '<img data-file="abc">', '<img data-file="cadenza-file:abc">'])(
  "draws a block inside a note at %s and restores its place",
  async (marker) => {
    installIO(true);
    const root = document.createElement("div");
    root.innerHTML = marker;
    const box = document.createElement("div");
    document.body.replaceChildren(root, box);
    const file = { name: "week.html", type: "text/html", size: 44, sha256: "abc", block: { name: "week", version: 1, data: {} } };
    const viewer = renderPost(box, [{ index: 0, file }], options({ blockRoot: root }));
    expect(root.querySelector(".cz-webpage")).not.toBeNull();
    expect(box.querySelector(".cz-webpage")).toBeNull();
    viewer.destroy();
    expect(root.innerHTML).toBe(marker);
  },
);

it("reads placed files only from JSON scripts", () => {
  page([metrics]);
  document.getElementById("cz-fallback")!.innerHTML = '<section id="cz-placed">Introduction</section>';
  expect(bootPage(document, renderPost)).toBe(true);
});
