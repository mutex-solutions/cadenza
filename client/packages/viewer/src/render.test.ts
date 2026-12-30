import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderAttachment, renderPost, setLazyLoaders, injectStyles, VERSION } from "./core.ts";
import { BUILTINS, extraBlocks, md, ref, slotAttachment, templateAttachment, toView } from "./test/fixtures.ts";
import { flush, installIO, options } from "./test/setup.ts";
import { prepareMarkdownTables } from "./table-scroll.ts";

const SELECTOR: Record<string, string> = {
  text: ".cz-md",
  callout: ".cz-callout[role=note]",
  checklist: "ul.cz-checklist li",
  list: "ul.cz-list li .cz-md",
  image: ".cz-image img",
  gallery: ".cz-gallery .cz-gallery-item img",
  compare: ".cz-compare .cz-compare-after img",
  video: "video[controls][playsinline]",
  chart: ".cz-chart pre.cz-source",
  table: "table.cz-table tbody tr",
  metrics: ".cz-metrics .cz-metric",
  code: ".cz-code .cz-line[data-line='1']",
  diff: ".cz-diff .cz-line",
  diagram: ".cz-diagram pre.cz-source",
  file: ".cz-file button",
  webpage: ".cz-webpage .cz-page",
  links: ".cz-links a[href]",
  choices: ".cz-choice h4",
};

const never = () => new Promise<never>(() => undefined);

beforeEach(() => {
  document.body.innerHTML = "";
  installIO(true);
  setLazyLoaders({ chart: never, diagram: never });
});

it("heads a block somebody added with its name, not with the server's name for the place", () => {
  const file = { ...ref("week.html", "text/html"), block: { name: "weekly-numbers", version: 1, data: {} } };
  const slots = [
    { name: "added_1", label: "", block: "webpage", value: { file } },
    { name: "added_2", label: "", block: "checklist", value: [] },
  ];
  const el = renderAttachment(
    { index: 0, data: { template: "plan", version: 1, slots } } as Parameters<typeof renderAttachment>[0],
    options(),
  );
  expect([...el.querySelectorAll("h3")].map((h) => h.textContent)).toEqual(["Weekly numbers", "Checklist"]);
});

describe("built-in templates", () => {
  it("covers all 15 built-ins", () => {
    expect(BUILTINS).toHaveLength(15);
  });

  for (const t of BUILTINS) {
    it(`renders every slot of the ${t.name} example`, async () => {
      const view = toView(t);
      const el = document.createElement("div");
      document.body.append(el);
      renderPost(el, [templateAttachment(view)], options());
      await flush();
      expect(view.slots.length).toBe(Object.keys(t.example).length);
      for (const s of view.slots) {
        const slot = el.querySelector(`.cz-slot[data-slot="${s.name}"][data-block="${s.block}"]`);
        expect(slot, `${t.name}.${s.name}`).not.toBeNull();
        expect(slot!.querySelector("h3")!.textContent).toBe(s.label);
        expect(slot!.querySelector(SELECTOR[s.block as string]!), `${t.name}.${s.name} (${s.block})`).not.toBeNull();
      }
    });
  }

  it("renders compare, webpage and file blocks", async () => {
    const el = document.createElement("div");
    renderPost(el, [templateAttachment(extraBlocks)], options());
    await flush();
    await flush();
    for (const s of extraBlocks.slots)
      expect(el.querySelector(`.cz-slot[data-slot="${s.name}"] ${SELECTOR[s.block as string]}`)).not.toBeNull();
    expect(el.querySelector(".cz-compare-block figcaption")!.textContent).toBe("Before vs after");
  });

  it("reads app controls and status in English without changing the words beside them", () => {
    const el = document.createElement("div");
    el.lang = "vi";
    const plan = toView(BUILTINS.find((t) => t.name === "plan")!);
    const diagram = slotAttachment("diagram", { mermaid: "graph TD; A-->B" }, "flow", "Flow", 2);
    const viewer = renderPost(el, [templateAttachment(extraBlocks), templateAttachment(plan, 1), diagram], options());
    const controls = el.querySelectorAll(
      "button, input, [role=status], .cz-loading, .cz-counter, .cz-tag, .cz-checklist .cz-visually-hidden",
    );
    expect(controls.length).toBeGreaterThan(0);
    for (const control of controls) expect.soft(control.closest("[lang]")?.getAttribute("lang"), control.outerHTML).toBe("en");
    for (const item of el.querySelectorAll("figcaption, .cz-checklist .cz-md, .cz-file-name")) {
      expect(item.closest("[lang]")?.getAttribute("lang")).toBe("vi");
    }
    viewer.destroy();
  });

  it("draws block details: callout tone, checklist state, table numbers, metrics deltas, links", async () => {
    const el = document.createElement("div");
    const inc = BUILTINS.find((t) => t.name === "incident")!;
    const exp = BUILTINS.find((t) => t.name === "experiment")!;
    const plan = BUILTINS.find((t) => t.name === "plan")!;
    const dr = BUILTINS.find((t) => t.name === "data-report")!;
    renderPost(
      el,
      [toView(inc), toView(exp), toView(plan), toView(dr)].map((v, i) => templateAttachment(v, i)),
      options(),
    );
    expect(el.querySelector(".cz-callout")!.classList.contains("cz-tone-success")).toBe(true);
    const items = el.querySelectorAll('[data-index="2"] .cz-checklist li');
    expect(Array.from(items).map((li) => li.getAttribute("data-done"))).toEqual(["true", "false", "false"]);
    const metric = el.querySelector('[data-index="1"] .cz-metric')!;
    expect(metric.querySelector(".cz-metric-value")!.textContent).toBe("19 ms");
    expect(metric.querySelector(".cz-delta")!.textContent).toBe("−55%");
    expect(metric.querySelector(".cz-metric-change")!.classList.contains("cz-good")).toBe(true);
    const tds = el.querySelectorAll('[data-index="3"] .cz-table-wrap tbody tr:first-child td');
    expect(Array.from(tds).map((td) => [td.textContent, td.className])).toEqual([
      ["Free", ""],
      ["9,100", "cz-num"],
      ["4.2", "cz-num"],
    ]);
    const heads = el.querySelectorAll('[data-index="3"] .cz-table-wrap thead th');
    expect(Array.from(heads).map((th) => th.className)).toEqual(["", "cz-num", "cz-num"]);
    // "Churn" went from 3.8% to 3.1%, and lower is good.
    const churn = el.querySelectorAll('[data-index="3"] .cz-metric')[1]!;
    expect(churn.querySelector(".cz-metric-change")!.classList.contains("cz-good")).toBe(true);
  });

  it("opens links through openLink", () => {
    const o = options();
    const research = BUILTINS.find((t) => t.name === "research")!;
    const el = renderAttachment(templateAttachment(toView(research)), o);
    const a = el.querySelector<HTMLAnchorElement>(".cz-links a")!;
    expect(a.getAttribute("rel")).toBe("noopener noreferrer");
    expect(a.getAttribute("target")).toBe("_blank");
    a.click();
    expect(o.openLink).toHaveBeenCalledWith("https://modelcontextprotocol.io/specification");
  });
});

describe("XSS safety", () => {
  const evil = "<img src=x onerror=alert(1)><script>alert(2)</script>";
  const noHtml = (el: Element) => {
    expect(el.querySelector("img[onerror], script")).toBeNull();
  };

  const cases: [string, unknown][] = [
    ["gallery", [{ file: ref("./a.png", "image/webp"), caption: evil }]],
    ["compare", { before: { file: ref("./a.png", "image/webp") }, after: { file: ref("./b.png", "image/webp") }, caption: evil }],
    ["table", { columns: [evil], rows: [[evil, 1, null, true]] }],
    ["code", { code: evil, filename: evil, language: evil }],
    ["diff", { diff: `--- ${evil}\n+++ b\n@@ -1 +1 @@\n-${evil}\n+${evil}\n`, filename: evil }],
    ["links", [{ title: evil, url: "https://ok.test" }]],
    ["metrics", [{ label: evil, value: evil, unit: evil, before: evil }]],
    ["choices", [{ title: evil, pros: [evil], cons: [evil] }, { title: "b" }]],
    ["file", { file: { ...ref("./x.bin", "application/octet-stream"), name: evil } }],
    ["chart", { mark: evil }],
    ["diagram", { mermaid: evil }],
    ["unknown-block", { anything: evil }],
  ];
  for (const [block, value] of cases) {
    it(`keeps ${block} text as text`, async () => {
      const el = renderAttachment(slotAttachment(block, value, "s", evil), options());
      document.body.append(el);
      await flush();
      noHtml(el);
      expect(el.textContent).toContain("<img src=x onerror=alert(1)>");
      expect(el.querySelector("h3")!.textContent).toBe(evil);
    });
  }

  it("does not link javascript: or other non-web URLs", () => {
    const el = renderAttachment(
      slotAttachment("links", [
        { title: "bad", url: "javascript:alert(1)" },
        { title: "data", url: "data:text/html,x" },
      ]),
      options(),
    );
    expect(el.querySelectorAll("a")).toHaveLength(0);
    expect(el.textContent).toContain("bad");
  });

  it("renders markdown HTML as HTML and locks its links", () => {
    const o = options();
    const el = renderAttachment(
      slotAttachment("text", {
        md: "x",
        html: '<p>Hi <strong>there</strong> <a href="https://a.test">a</a> <a href="javascript:alert(1)">b</a></p>',
      }),
      o,
    );
    expect(el.querySelector(".cz-md strong")!.textContent).toBe("there");
    const [good, bad] = Array.from(el.querySelectorAll<HTMLAnchorElement>(".cz-md a"));
    expect(good!.getAttribute("rel")).toBe("noopener noreferrer");
    expect(good!.getAttribute("target")).toBe("_blank");
    expect(bad!.hasAttribute("href")).toBe(false);
    good!.click();
    expect(o.openLink).toHaveBeenCalledWith("https://a.test");
  });

  it("brings its styles for a checklist without a table too, so its boxes are drawn", () => {
    document.getElementById("cz-viewer-styles")?.remove();
    const root = document.createElement("div");
    root.innerHTML = '<ul><li><input checked disabled type="checkbox"> a</li></ul>';
    prepareMarkdownTables(root);
    expect(document.getElementById("cz-viewer-styles")).not.toBeNull();
  });

  it("names a task list's boxes for a screen reader", () => {
    const html = '<ul><li><input checked="" disabled="" type="checkbox"> a</li><li><input disabled="" type="checkbox"> b</li></ul>';
    const el = renderAttachment(slotAttachment("text", { md: "- [x] a", html }), options());
    el.lang = "vi";
    expect([...el.querySelectorAll("input")].map((box) => box.closest("[lang]")?.getAttribute("lang"))).toEqual(["en", "en"]);
    expect([...el.querySelectorAll("input")].map((b) => b.getAttribute("aria-label"))).toEqual(["Done", "To do"]);
  });

  it("renders markdown in callouts, lists, checklists and choices", () => {
    const html = { md: "**b**", html: "<p><strong>b</strong></p>" };
    for (const [block, value] of [
      ["callout", { tone: "warning", text: html }],
      ["list", [html]],
      ["checklist", [{ text: html, done: false }]],
      ["choices", [{ title: "a", text: html }, { title: "c" }]],
    ] as [string, unknown][]) {
      const el = renderAttachment(slotAttachment(block, value), options());
      expect(el.querySelector(".cz-md strong"), block).not.toBeNull();
    }
  });

  it("falls back to text when a markdown field has no html", () => {
    const el = renderAttachment(slotAttachment("text", "<b>raw</b>"), options());
    expect(el.querySelector("b")).toBeNull();
    expect(el.textContent).toContain("<b>raw</b>");
  });

  it("ignores an unknown callout tone", () => {
    const el = renderAttachment(slotAttachment("callout", { tone: "x onclick=1", text: md("t") }), options());
    expect(el.querySelector(".cz-callout")!.className).toBe("cz-md cz-callout cz-tone-info");
  });
});

describe("files", () => {
  it("shows the preview first, then the full image; a tap opens the full image", async () => {
    const o = options();
    const f = ref("./a.png", "image/webp");
    const el = renderAttachment({ index: 0, file: f }, o);
    await flush();
    await flush();
    const img = el.querySelector("img")!;
    expect(o.resolveFile).toHaveBeenCalledWith(f.preview_sha256);
    expect(o.resolveFile).toHaveBeenCalledWith(f.sha256, f.name);
    expect(img.getAttribute("src")).toBe(`https://files.test/${f.preview_sha256}`);
    expect(img.dataset.full).toBe(`https://files.test/${f.sha256}`);
    expect(img.getAttribute("loading")).toBe("lazy");
    img.click();
    expect(o.openLink).toHaveBeenCalledWith(`https://files.test/${f.sha256}`);
  });

  it("uses the full image when there's no preview", async () => {
    const f = { ...ref("./a.png", "image/webp"), preview_sha256: undefined };
    const el = renderAttachment({ index: 0, file: f }, options());
    await flush();
    expect(el.querySelector("img")!.getAttribute("src")).toBe(`https://files.test/${f.sha256}`);
  });

  it("says so and offers the file when a picture can't be drawn, though not for its preview", async () => {
    const plain = { ...ref("./a.png", "image/webp"), preview_sha256: undefined };
    const el = renderAttachment({ index: 0, file: plain }, options());
    await flush();
    el.querySelector("img")!.dispatchEvent(new Event("error"));
    expect(el.querySelector("img")).toBeNull();
    expect(el.textContent).toContain("This picture can't be shown.");
    el.lang = "vi";
    expect(el.querySelector(".cz-unavailable")?.closest("[lang]")?.getAttribute("lang")).toBe("en");
    expect(el.querySelector(".cz-file button")!.textContent).toBe("Download");

    const both = renderAttachment({ index: 0, file: ref("./a.png", "image/webp") }, options());
    await flush();
    await flush();
    both.querySelector("img")!.dispatchEvent(new Event("error"));
    expect(both.querySelector("img")).not.toBeNull();
  });

  it("waits until a file is near the screen before resolving it", async () => {
    installIO(false);
    const o = options();
    const el = renderAttachment({ index: 0, file: ref("./v.mp4", "video/mp4") }, o);
    await flush();
    expect(o.resolveFile).not.toHaveBeenCalled();
    const { FakeIO } = await import("./test/setup.ts");
    FakeIO.fireAll();
    await flush();
    expect(el.querySelector("video")!.getAttribute("src")).toMatch(/^https:\/\/files.test\//);
  });

  it("a video downloads under its name, in the browser or through the app", async () => {
    const saved: string[] = [];
    const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
      saved.push(`${this.href} as ${this.download}`);
    });
    const web = options({ openLink: undefined });
    const file = ref("./demo.mp4", "video/mp4");
    const btn = renderAttachment({ index: 0, file }, web).querySelector<HTMLButtonElement>(".cz-video-wrap button")!;
    expect(btn.textContent).toBe("Download");
    expect(btn.getAttribute("aria-label")).toBe(`Download ${file.name}`);
    btn.click();
    await flush();
    expect(web.resolveFile).toHaveBeenCalledWith(file.sha256, file.name);
    expect(saved).toEqual([`https://files.test/${file.sha256} as ${file.name}`]);
    click.mockRestore();

    const phone = options();
    renderAttachment({ index: 0, file }, phone).querySelector<HTMLButtonElement>(".cz-video-wrap button")!.click();
    await flush();
    expect(phone.openLink).toHaveBeenCalledWith(`https://files.test/${file.sha256}`);
  });

  it("shows 'unavailable' when a file can't be resolved", async () => {
    const o = options({ resolveFile: vi.fn(async () => Promise.reject(new Error("down"))) });
    for (const f of [ref("./a.png", "image/webp"), ref("./v.mp4", "video/mp4"), ref("./p.html", "text/html")]) {
      const el = renderAttachment({ index: 0, file: f }, o);
      await flush();
      await flush();
      expect(el.querySelector(".cz-unavailable"), f.type).not.toBeNull();
      expect(el.textContent).toContain("Can't load this");
      el.lang = "vi";
      expect(el.querySelector(".cz-unavailable")?.closest("[lang]")?.getAttribute("lang")).toBe("en");
    }
  });

  it("file cards open or download through openLink, or say the file is unavailable", async () => {
    const o = options();
    const pdf = renderAttachment({ index: 0, file: ref("./spec.pdf", "application/pdf") }, o);
    const btn = pdf.querySelector("button")!;
    expect(btn.textContent).toBe("Open PDF");
    expect(pdf.textContent).toContain("1.2 KB");
    btn.click();
    await flush();
    expect(o.openLink).toHaveBeenCalledWith(expect.stringMatching(/^https:\/\/files.test\//));
    const other = renderAttachment(
      { index: 0, file: ref("./x.zip", "application/octet-stream") },
      options({ resolveFile: vi.fn(async () => Promise.reject(new Error())) }),
    );
    expect(other.querySelector("button")!.textContent).toBe("Download");
    other.querySelector("button")!.click();
    await flush();
    expect(other.querySelector(".cz-file-status")!.textContent).toMatch(/unavailable/);
  });

  it("a file card says what the file is, not how it is stored", () => {
    const line = (name: string, type: string) =>
      renderAttachment({ index: 0, file: ref(name, type) }, options()).querySelector(".cz-file-meta")!.textContent;
    expect(line("notes.md", "application/octet-stream")).toBe("MD · 1.2 KB");
    expect(line("spec.pdf", "application/pdf")).toBe("PDF · 1.2 KB");
    expect(line("Makefile", "application/octet-stream")).toBe("File · 1.2 KB");
  });

  it("says Download and downloads the signed file, with no blank tab, where files don't open in the app", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
    try {
      const pdf = renderAttachment({ index: 0, file: ref("spec.pdf", "application/pdf") }, options({ openLink: undefined }));
      expect(pdf.querySelector("button")!.textContent).toBe("Download");
      pdf.querySelector("button")!.click();
      await flush();
      expect(open).not.toHaveBeenCalled();
      expect(click).toHaveBeenCalledOnce();
      expect(click.mock.instances[0]).toMatchObject({ download: "spec.pdf" });
    } finally {
      open.mockRestore();
      click.mockRestore();
    }
  });

  it("says when an attachment has no usable data", () => {
    const el = renderAttachment({ index: 0, template: "x", data: { nope: 1 } }, options());
    expect(el.textContent).toContain("can't be shown");
    el.lang = "vi";
    expect(el.querySelector(".cz-unavailable")?.closest("[lang]")?.getAttribute("lang")).toBe("en");
  });
});

describe("post layout", () => {
  it("shows a counter and moves between attachments", () => {
    const el = document.createElement("div");
    const atts = [0, 1, 2].map((i) => slotAttachment("text", md(`a${i}`), "s", "L", i));
    // Moving on scrolls the strip sideways and never the page: nothing is asked to come into view.
    const scrolled: string[] = [];
    const proto = HTMLElement.prototype as unknown as { scrollIntoView: () => void; scrollTo: (to: object) => void };
    proto.scrollIntoView = () => scrolled.push("page");
    proto.scrollTo = function (this: HTMLElement, to: object) {
      scrolled.push(`${this.className}:${Object.keys(to).join()}`);
    };
    const v = renderPost(el, atts, options());
    const counter = el.querySelector(".cz-counter")!;
    const [prev, next] = Array.from(el.querySelectorAll<HTMLButtonElement>(".cz-nav button"));
    expect(counter.textContent).toBe("1 / 3");
    expect(prev!.disabled).toBe(true);
    expect(prev!.getAttribute("aria-label")).toBe("Previous attachment");
    next!.click();
    expect(counter.textContent).toBe("2 / 3");
    v.show(2);
    expect(counter.textContent).toBe("3 / 3");
    expect(next!.disabled).toBe(true);
    v.show(99);
    expect(counter.textContent).toBe("3 / 3");
    expect(scrolled).toEqual(Array(3).fill("cz-track:left,behavior"));
    expect(el.querySelector(".cz-post")!.getAttribute("data-count")).toBe("3");
    expect(el.querySelectorAll(".cz-attachment")).toHaveLength(3);
  });

  it("moves at once for a reader who asks for less motion", () => {
    const moves: (string | undefined)[] = [];
    const proto = HTMLElement.prototype as unknown as { scrollTo: (to: ScrollToOptions) => void };
    proto.scrollTo = (to) => void moves.push(to.behavior);
    const v = renderPost(
      document.createElement("div"),
      [slotAttachment("text", md("a"), "s", "L", 0), slotAttachment("text", md("b"), "s", "L", 1)],
      options(),
    );
    for (const matches of [false, true]) {
      vi.stubGlobal("matchMedia", (q: string) => ({ matches: matches && q === "(prefers-reduced-motion: reduce)" }));
      v.show(1);
    }
    vi.unstubAllGlobals();
    expect(moves).toEqual(["smooth", "auto"]);
  });

  it("side by side, gives the strip the height of the attachment on screen", () => {
    const el = document.createElement("div");
    const v = renderPost(
      el,
      [0, 1].map((i) => slotAttachment("text", md(`a${i}`), "s", "L", i)),
      options(),
    );
    const track = el.querySelector<HTMLElement>(".cz-track")!;
    el.querySelectorAll<HTMLElement>(".cz-attachment").forEach((s, i) =>
      Object.defineProperty(s, "offsetHeight", { value: [3000, 170][i] }),
    );
    v.show(0);
    expect(track.style.getPropertyValue("--cz-strip-h")).toBe("3000px");
    v.show(1);
    expect(track.style.getPropertyValue("--cz-strip-h")).toBe("170px");
  });

  it("injects styles once and cleans up on destroy", () => {
    const el = document.createElement("div");
    const v = renderPost(el, [slotAttachment("text", md("x"))], options());
    renderPost(document.createElement("div"), [], options());
    injectStyles(document);
    expect(document.querySelectorAll("#cz-viewer-styles")).toHaveLength(1);
    // A section's letter is for the eye: a screen reader would say "[]" before each heading.
    expect(document.querySelector("#cz-viewer-styles")?.textContent).toContain('attr(data-letter) "]" / ""');
    expect(v.element.classList.contains("cz-post")).toBe(true);
    v.destroy();
    expect(el.children).toHaveLength(0);
    expect(VERSION).toMatch(/^\d+\.\d+\.\d+$/);
  });

  it("lets webpages go full screen", async () => {
    const el = renderAttachment({ index: 0, file: ref("./p.html", "text/html") }, options());
    const btn = el.querySelector<HTMLButtonElement>(".cz-fullscreen-btn")!;
    btn.click();
    expect(el.querySelector(".cz-webpage")!.classList.contains("cz-fullscreen")).toBe(true);
    expect(btn.getAttribute("aria-pressed")).toBe("true");
    // Its place in the post is held meanwhile, so the reader comes back to where they were.
    expect(el.querySelector(".cz-webpage")!.previousElementSibling!.className).toBe("cz-page-hold");
    btn.click();
    expect(el.querySelector(".cz-webpage")!.classList.contains("cz-fullscreen")).toBe(false);
    expect(el.querySelector(".cz-page-hold")).toBeNull();
  });

  it("leaves full screen on Esc and keeps the key from the host, only then", async () => {
    const host = vi.fn();
    document.addEventListener("keydown", host);
    const el = renderAttachment({ index: 0, file: ref("./p.html", "text/html") }, options());
    const box = el.querySelector(".cz-webpage")!;
    const btn = el.querySelector<HTMLButtonElement>(".cz-fullscreen-btn")!;
    const esc = () => document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
    try {
      esc();
      expect(host).toHaveBeenCalledOnce();
      btn.click();
      document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "j", bubbles: true }));
      expect(box.classList.contains("cz-fullscreen")).toBe(true);
      expect(host).toHaveBeenCalledTimes(2);
      esc();
      expect(box.classList.contains("cz-fullscreen")).toBe(false);
      expect(btn.textContent).toBe("Full screen");
      expect(btn.getAttribute("aria-pressed")).toBe("false");
      expect(host).toHaveBeenCalledTimes(2);
      esc();
      expect(host).toHaveBeenCalledTimes(3);
    } finally {
      document.removeEventListener("keydown", host);
    }
  });

  it("moves the compare slider", () => {
    const el = renderAttachment(templateAttachment(extraBlocks), options());
    const range = el.querySelector<HTMLInputElement>(".cz-compare-range")!;
    expect(range.getAttribute("aria-label")).toMatch(/slide to compare/);
    range.value = "20";
    range.dispatchEvent(new Event("input"));
    expect(el.querySelector<HTMLElement>(".cz-compare-after")!.style.clipPath).toBe("inset(0 0 0 20%)");
  });

  it("gives attachments side by side a Tab stop with a name", () => {
    vi.stubGlobal("ResizeObserver", undefined); // without it the box counts as one that scrolls
    try {
      const el = document.createElement("div");
      const viewer = renderPost(el, [{ index: 0 }, { index: 1 }], options());
      const track = el.querySelector<HTMLElement>(".cz-track")!;
      expect([track.tabIndex, track.getAttribute("aria-label")]).toEqual([0, "Attachments"]);
      viewer.destroy();
    } finally {
      vi.unstubAllGlobals();
      installIO();
    }
  });
});

describe("the place of a picture", () => {
  const sized = { ...ref("./a.png", "image/webp"), width: 1600, height: 900 };

  it("is kept before the picture and its preview come, and follows the picture itself once it is there", async () => {
    const img = renderAttachment({ index: 0, file: sized }, options()).querySelector("img")!;
    expect([img.getAttribute("width"), img.getAttribute("height")]).toEqual(["1600", "900"]);
    // Safari goes by the shape alone while a picture with words has no address.
    expect(img.style.aspectRatio).toBe("1600 / 900");
    await flush();
    await flush();
    img.dispatchEvent(new Event("load")); // the preview, which is smaller
    expect([img.getAttribute("width"), img.style.aspectRatio]).toEqual(["1600", ""]);
    img.src = img.dataset.full!;
    img.dispatchEvent(new Event("load"));
    expect([img.getAttribute("width"), img.getAttribute("height")]).toEqual([null, null]);
  });

  it("is unknown for a picture posted before sizes were said", () => {
    const img = renderAttachment({ index: 0, file: ref("./a.png", "image/webp") }, options()).querySelector("img")!;
    expect(img.hasAttribute("width")).toBe(false);
  });
});

it("a small video isn't drawn larger than it is", () => {
  const v = renderAttachment({ index: 0, file: ref("./v.mp4", "video/mp4") }, options()).querySelector("video")!;
  Object.defineProperty(v, "videoWidth", { value: 320 });
  v.dispatchEvent(new Event("loadedmetadata"));
  expect(v.style.maxWidth).toBe("320px");
});

it("keeps only Markdown markup in a text part", () => {
  const html = '<p class="extra"><strong>Notes</strong><input type="text"><style>p{color:red}</style></p>';
  const el = renderAttachment(slotAttachment("text", { md: "Notes", html }), options());
  expect(el.querySelector(".cz-md")?.innerHTML).toBe("<p><strong>Notes</strong></p>");
});
