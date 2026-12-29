import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderPost, setLazyLoaders } from "./core.ts";
import { openPages } from "./lazy/pages.ts";
import { findInPages, indexPages } from "./lazy/pages-find.ts";
import { pageMoves } from "./paged.ts";
import { pagedView, templateAttachment } from "./test/fixtures.ts";
import { flush, installIO, options } from "./test/setup.ts";
import type { PageMove, PagesHost, PostViewer } from "./types.ts";

const never = () => new Promise<never>(() => undefined);

/** Where each element's top is on the fake screen; scrolling moves them all. */
let tops = new Map<Element, number>();
let scrolled = 0;
const scroller = { top: () => 0, by: (dy: number) => void (scrolled += dy) };

beforeEach(() => {
  document.body.innerHTML = "";
  installIO(true);
  tops = new Map();
  scrolled = 0;
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
    const y = (tops.get(this) ?? 0) - scrolled;
    return { top: y, bottom: y + 100, left: 0, right: 0, width: 0, height: 100, x: 0, y, toJSON: () => ({}) };
  });
});
afterEach(() => vi.restoreAllMocks());

async function paged(host: PagesHost = {}): Promise<{ el: HTMLElement; viewer: PostViewer; moves: PageMove[] }> {
  setLazyLoaders({ chart: never, diagram: never, pages: async () => ({ openPages }) });
  const moves: PageMove[] = [];
  const el = document.createElement("div");
  document.body.append(el);
  const viewer = renderPost(el, [templateAttachment(pagedView)], options({ pages: { scroller, onMove: (m) => moves.push(m), ...host } }));
  await flush();
  return { el, viewer, moves };
}

const shown = (el: HTMLElement) => [...el.querySelectorAll<HTMLElement>(".cz-page")].filter((p) => !p.hidden).map((p) => p.dataset.page);
const slot = (el: HTMLElement, name: string) => el.querySelector<HTMLElement>(`.cz-slot[data-slot="${name}"]`)!;
const button = (el: HTMLElement, text: string) =>
  [...el.querySelectorAll(".cz-attachment button")].find((b) => b.textContent === text) as HTMLButtonElement;
const click = (el: Element) => el.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));

describe("a post without pages", () => {
  it("never loads the pages code, and keeps links to pages inert", async () => {
    const pages = vi.fn(never);
    setLazyLoaders({ chart: never, diagram: never, pages });
    const el = document.createElement("div");
    const flat = { ...pagedView, pages: undefined };
    renderPost(el, [templateAttachment(flat)], options({ pages: {} }));
    await flush();
    expect(pages).not.toHaveBeenCalled();
    expect(el.querySelector("a[href^='#']")).toBeNull();
    expect(slot(el, "steps").querySelector("h3")!.textContent).toBe("Plan / Build order");
  });
});

describe("a question's place on a paged post", () => {
  it("goes onto the page with its part when the app made it before the pages were here, and stays last for the whole post", async () => {
    setLazyLoaders({ chart: never, diagram: never, pages: async () => ({ openPages }) });
    const el = document.createElement("div");
    document.body.append(el);
    const viewer = renderPost(el, [templateAttachment(pagedView)], options({ pages: { scroller } }));
    const early = viewer.placeAfter(0, "steps")!;
    const whole = viewer.placeAfter(0)!;
    await flush();
    expect(early.previousElementSibling).toBe(slot(el, "steps"));
    expect(early.parentElement).toBe(slot(el, "steps").closest(".cz-page"));
    expect(whole.parentElement!.lastElementChild).toBe(whole);
    const late = viewer.placeAfter(0, "checks")!;
    expect(late.parentElement).toBe(slot(el, "checks").closest(".cz-page"));
  });
});

describe("a paged post where pages can't show", () => {
  it("shows every part in order under its label when the host has no pages", async () => {
    const pages = vi.fn(never);
    setLazyLoaders({ chart: never, diagram: never, pages });
    const el = document.createElement("div");
    renderPost(el, [templateAttachment(pagedView)], options());
    await flush();
    expect(pages).not.toHaveBeenCalled();
    expect([...el.querySelectorAll(".cz-slot > h3")].map((h) => h.textContent)).toEqual([
      "Review",
      "Plan / Build order",
      "Plan / How we check",
      "Sharing / Link rules",
    ]);
    expect(el.querySelector(".cz-paging, .cz-pagebar")).toBeNull();
  });

  it("falls back to the list when the pages code doesn't load", async () => {
    setLazyLoaders({ chart: never, diagram: never, pages: () => Promise.reject(new Error("offline")) });
    const el = document.createElement("div");
    const viewer = renderPost(el, [templateAttachment(pagedView)], options({ pages: {} }));
    el.lang = "vi";
    expect(el.querySelector(".cz-paging .cz-loading")?.closest("[lang]")?.getAttribute("lang")).toBe("en");
    await flush();
    expect(el.querySelector(".cz-paging, .cz-loading")).toBeNull();
    expect(el.querySelectorAll(".cz-slot")).toHaveLength(4);
    expect(viewer.pageBack()).toBe(false);
  });
});

describe("pages", () => {
  it("opens on the first page, with headings instead of labels and no heading where a part has none", async () => {
    const { el } = await paged();
    expect(shown(el)).toEqual(["start"]);
    expect(el.querySelector(".cz-pagepos")!.textContent).toBe("1 of 3");
    expect(slot(el, "intro").querySelector("h3")).toBeNull();
    expect(slot(el, "steps").querySelector("h3")!.textContent).toBe("Build order");
    expect(button(el, "‹ Back").hidden).toBe(true);
    expect(button(el, "‹").disabled).toBe(true);
  });

  it("steps with the arrows and the links at the foot without adding a step for Back", async () => {
    const { el, moves } = await paged();
    click(button(el, "›"));
    expect(shown(el)).toEqual(["plan"]);
    expect(button(el, "‹ Review").hidden).toBe(false);
    click(button(el, "Sharing ›"));
    expect(shown(el)).toEqual(["sharing"]);
    expect(button(el, "›").disabled).toBe(true);
    expect(button(el, "‹ Back").hidden).toBe(true);
    expect(moves.map((m) => [m.page, m.how, m.depth, m.index, m.count])).toEqual([
      ["plan", "replace", 0, 1, 3],
      ["sharing", "replace", 0, 2, 3],
    ]);
  });

  it("follows a link to a page and to a part, and leaves a link to nothing as plain words", async () => {
    const { el, moves } = await paged();
    const links = [...slot(el, "intro").querySelectorAll("a")];
    expect(links.map((a) => a.getAttribute("href"))).toEqual(["#plan", "#sharing/rules", null]);
    expect(links[2]!.classList.contains("cz-inner")).toBe(false);
    tops.set(slot(el, "rules"), 500);
    click(links[1]!);
    expect(shown(el)).toEqual(["sharing"]);
    expect(scrolled).toBe(500 - 12);
    expect(document.activeElement).toBe(slot(el, "rules"));
    expect(moves.at(-1)).toMatchObject({ page: "sharing", part: "rules", title: "Sharing", how: "push", depth: 1 });
  });

  it("lets a modified click through, so a page opens in a new tab", async () => {
    const { el } = await paged({ href: (p) => `/a/t_1?page=${p.page}` });
    const a = slot(el, "intro").querySelector("a")!;
    expect(a.getAttribute("href")).toBe("/a/t_1?page=plan");
    const e = new MouseEvent("click", { bubbles: true, cancelable: true, ctrlKey: true });
    a.dispatchEvent(e);
    expect(e.defaultPrevented).toBe(false);
    expect(shown(el)).toEqual(["start"]);
  });

  it("keeps a folded part closed until it is tapped, and opens it for a link", async () => {
    const { el, viewer } = await paged();
    const checks = slot(el, "checks");
    const fold = checks.querySelector<HTMLButtonElement>("button.cz-fold")!;
    expect(fold.textContent).toBe("How we check");
    expect(fold.getAttribute("aria-expanded")).toBe("false");
    expect(checks.classList.contains("cz-folded")).toBe(true);
    click(fold);
    expect(checks.classList.contains("cz-folded")).toBe(false);
    click(fold);
    expect(checks.classList.contains("cz-folded")).toBe(true);
    expect(viewer.openPage({ page: "plan", part: "checks" })).toBe(true);
    expect(checks.classList.contains("cz-folded")).toBe(false);
    expect(fold.getAttribute("aria-expanded")).toBe("true");
  });

  it("goes Back to the exact place: page, scroll, folds and the link that was followed", async () => {
    const { el, viewer, moves } = await paged();
    viewer.openPage({ page: "plan" }, "replace");
    const checks = slot(el, "checks");
    click(checks.querySelector("button.cz-fold")!);
    tops.set(slot(el, "steps"), -400);
    tops.set(checks, 30);
    const link = checks.querySelector<HTMLAnchorElement>("a")!;
    link.focus();
    click(link);
    expect(shown(el)).toEqual(["start"]);
    viewer.openPage({ page: "sharing" });
    click(slot(el, "checks").querySelector("button.cz-fold")!); // closed while away
    scrolled = 0;
    tops.set(checks, 230); // the page is laid out anew
    expect(viewer.pageBack()).toBe(true);
    expect(shown(el)).toEqual(["start"]);
    expect(viewer.pageBack()).toBe(true);
    expect(shown(el)).toEqual(["plan"]);
    expect(checks.classList.contains("cz-folded")).toBe(false);
    expect(230 - scrolled).toBe(30);
    expect(document.activeElement).toBe(link);
    expect(moves.at(-1)).toMatchObject({ page: "plan", how: "back", depth: 0 });
    expect(viewer.pageBack()).toBe(false);
  });

  it("uses the host's Back for its own button when the host keeps the history", async () => {
    const back = vi.fn();
    const { el, viewer } = await paged({ back });
    viewer.openPage({ page: "plan" });
    click(button(el, "‹ Back"));
    expect(back).toHaveBeenCalledOnce();
    expect(shown(el)).toEqual(["plan"]);
  });

  it("opens on the place the address names, and says so when the page is not there", async () => {
    const at = await paged({ at: { page: "plan", part: "checks" } });
    expect(shown(at.el)).toEqual(["plan"]);
    expect(slot(at.el, "checks").classList.contains("cz-folded")).toBe(false);
    expect(at.moves).toEqual([expect.objectContaining({ page: "plan", part: "checks", how: "replace", depth: 0 })]);
    const gone = await paged({ at: { page: "removed" } });
    expect(shown(gone.el)).toEqual(["start"]);
    expect(gone.el.querySelector(".cz-page-note:not([hidden])")!.textContent).toBe("That page isn't in this version.");
    expect(gone.moves).toEqual([expect.objectContaining({ page: "start", how: "replace" })]);
    click(button(gone.el, "›"));
    expect(gone.el.querySelector<HTMLElement>(".cz-page-note")!.hidden).toBe(true);
  });

  it("shows a pin's page and opens its fold", async () => {
    const { el, viewer } = await paged();
    viewer.setMarkers([{ id: "r1", label: "1", spot: { attachment: 0, block: "checks" } }]);
    expect(slot(el, "checks").querySelector("h3 .cz-marker")!.textContent).toBe("1");
    viewer.showSpot({ attachment: 0, block: "checks" });
    expect(shown(el)).toEqual(["plan"]);
    expect(slot(el, "checks").classList.contains("cz-folded")).toBe(false);
    expect(button(el, "‹ Back").hidden).toBe(false);
  });

  it("shows the attachment of a spot that no page has, the first one too, and none for an attachment that isn't there", () => {
    const sections = [0, 1].map((i) => Object.assign(document.createElement("section"), { id: `a${i}` }));
    sections.forEach((section, i) => (section.dataset.index = String(i)));
    const went: number[] = [];
    const { showSpot } = pageMoves([], sections, (i) => went.push(i));
    showSpot({ attachment: 0, block: "intro" });
    showSpot({ attachment: 1 });
    showSpot({ attachment: 7 });
    expect(went).toEqual([0, 1]);
  });

  it("opens the page of a question without a step for Back", async () => {
    const { el, viewer, moves } = await paged();
    viewer.showSpot({ attachment: 0, block: "checks" }, "replace");
    viewer.showSpot({ attachment: 0, block: "rules" }, "replace");
    expect(shown(el)).toEqual(["sharing"]);
    expect(button(el, "‹ Back").hidden).toBe(true);
    expect(moves.map((m) => m.how)).toEqual(["replace", "replace"]);
    expect(viewer.pageBack()).toBe(false);
  });

  it("keeps a pin that was drawn before the pages loaded, also on a part without a heading", async () => {
    let load: (m: { openPages: typeof openPages }) => void = () => undefined;
    setLazyLoaders({ chart: never, diagram: never, pages: () => new Promise((r) => (load = r)) });
    const el = document.createElement("div");
    const viewer = renderPost(el, [templateAttachment(pagedView)], options({ pages: { scroller } }));
    viewer.setMarkers([{ id: "r1", label: "1", spot: { attachment: 0, block: "intro" } }]);
    expect(viewer.openPage({ page: "sharing" })).toBe(true);
    expect(viewer.openPage({ page: "nope" })).toBe(false);
    load({ openPages });
    await flush();
    expect(slot(el, "intro").querySelector(":scope > .cz-marker")!.textContent).toBe("1");
    expect(shown(el)).toEqual(["sharing"]);
  });

  it("tells the host of a step before anything on screen moves, so the browser keeps the old scroll place", async () => {
    const seen: [string[], number][] = [];
    const page: { el?: HTMLElement } = {};
    const { el, viewer } = await paged({ onMove: () => void (page.el && seen.push([shown(page.el) as string[], scrolled])) });
    page.el = el;
    tops.set(slot(el, "rules"), 500);
    viewer.openPage({ page: "sharing", part: "rules" });
    click(button(el, "Contents"));
    expect(seen).toEqual([
      [["start"], 0],
      [["sharing"], 488],
    ]);
  });

  it("returns focus to where it was outside the post too", async () => {
    const { viewer } = await paged();
    const pin = document.createElement("button");
    document.body.append(pin);
    pin.focus();
    viewer.showSpot({ attachment: 0, block: "checks" });
    expect(document.activeElement).not.toBe(pin);
    viewer.pageBack();
    expect(document.activeElement).toBe(pin);
  });

  it("says so when asked for a page it doesn't have", async () => {
    const { el, viewer } = await paged();
    expect(viewer.openPage({ page: "gone" })).toBe(false);
    expect(shown(el)).toEqual(["start"]);
    expect(el.querySelector(".cz-page-note:not([hidden])")!.textContent).toBe("That page isn't in this version.");
  });

  it("leaves the bar to a host that has its own, tells it the first page, and does what its buttons say", async () => {
    const { el, viewer, moves } = await paged({ ownBar: true });
    expect(el.querySelector<HTMLElement>(".cz-pagebar")!.hidden).toBe(true);
    expect(moves).toEqual([expect.objectContaining({ page: "start", index: 0, count: 3, how: "replace" })]);
    viewer.pressPage("next");
    expect(shown(el)).toEqual(["plan"]);
    viewer.pressPage("previous");
    viewer.pressPage("previous");
    expect(shown(el)).toEqual(["start"]);
    viewer.pressPage("contents");
    expect(moves.at(-1)).toMatchObject({ contents: true, how: "push", depth: 1 });
    viewer.pressPage("next");
    expect(shown(el)).toEqual([]);
    viewer.pressPage("contents");
    expect(shown(el)).toEqual(["start"]);
  });

  it("keeps its bar under the host's bars when those change, until the post goes", async () => {
    let head = 50;
    let changed = () => {};
    const stop = vi.fn();
    const onHead = (f: () => void) => ((changed = f), stop);
    const { el, viewer } = await paged({ head: () => head, onHead });
    const place = () => el.querySelector<HTMLElement>(".cz-paged")!.style.getPropertyValue("--cz-head");
    expect(place()).toBe("50px");
    head = 144;
    changed();
    expect(place()).toBe("144px");
    viewer.destroy();
    expect(stop).toHaveBeenCalledOnce();
  });

  it("keeps a new pin inside its headingless part after pages load", async () => {
    const { el, viewer } = await paged();
    viewer.setMarkers([{ id: "r1", label: "1", spot: { attachment: 0, block: "intro" } }]);
    const marker = el.querySelector(".cz-marker");
    expect(marker?.closest(".cz-slot")).toBe(slot(el, "intro"));
  });

  it("keeps Contents, for Find, and leaves out the arrows when there is one page", async () => {
    setLazyLoaders({ chart: never, diagram: never, pages: async () => ({ openPages }) });
    const el = document.createElement("div");
    document.body.append(el);
    const one = { ...pagedView, pages: [{ id: "start", title: "Review", slots: ["intro", "steps", "checks", "rules"] }] };
    renderPost(el, [templateAttachment(one)], options({ pages: { scroller } }));
    await flush();
    expect(el.querySelector<HTMLElement>(".cz-pagebar")!.hidden).toBe(false);
    expect(button(el, "Contents").hidden).toBe(false);
    expect([button(el, "‹").hidden, button(el, "›").hidden]).toEqual([true, true]);
    expect(el.querySelector<HTMLElement>(".cz-pagefoot")!.hidden).toBe(true);
  });
});

describe("contents", () => {
  it("reads navigation and search in English but page and fold titles in the artifact language", async () => {
    const { el, viewer } = await paged();
    el.lang = "vi";
    viewer.placeAfter(0, "checks");
    viewer.setMarkers([{ id: "r1", label: "1", spot: { attachment: 0, block: "checks" } }]);
    click(button(el, "Contents"));
    const language = (item: Element) => item.closest("[lang]")?.getAttribute("lang");
    expect.soft([...el.querySelectorAll(".cz-pagebar button")].map(language)).toEqual(["en", "en", "en", "en"]);
    for (const selector of [".cz-pagepos", ".cz-page-note", ".cz-contents input", ".cz-contents h2", ".cz-marker", ".cz-place"]) {
      expect.soft(language(el.querySelector(selector)!), selector).toBe("en");
    }
    for (const selector of [".cz-contents-page", ".cz-pagefoot button", ".cz-fold", ".cz-page h2"]) {
      expect(language(el.querySelector(selector)!), selector).toBe("vi");
    }
  });

  it("lists every page under its group, marks the open one and opens the one picked", async () => {
    const { el } = await paged();
    click(button(el, "Contents"));
    expect(shown(el)).toEqual([]);
    const panel = el.querySelector<HTMLElement>(".cz-contents")!;
    expect(panel.hidden).toBe(false);
    expect([...panel.querySelectorAll("li")].map((li) => li.textContent)).toEqual(["Review", "Plan", "Decisions", "Sharing"]);
    expect(panel.querySelector("[aria-current=page]")!.textContent).toBe("Review");
    click(panel.querySelectorAll("a")[1]!);
    expect(shown(el)).toEqual(["plan"]);
    expect(panel.hidden).toBe(true);
  });

  it("finds words in any page, also in a folded part, and opens the part", async () => {
    const { el, viewer } = await paged();
    click(button(el, "Contents"));
    const input = el.querySelector<HTMLInputElement>(".cz-contents input")!;
    expect(input.getAttribute("aria-label")).toBe("Find in this version");
    input.value = "shared PLAN";
    input.dispatchEvent(new Event("input"));
    const parts = [...el.querySelectorAll<HTMLElement>(".cz-contents-part")];
    expect(parts.map((a) => a.dataset.go)).toEqual(["plan/checks"]);
    expect(parts[0]!.textContent).toContain("How we check");
    expect(parts[0]!.textContent).toContain("Change a shared plan.");
    click(parts[0]!);
    expect(shown(el)).toEqual(["plan"]);
    expect(slot(el, "checks").classList.contains("cz-folded")).toBe(false);
    // Back returns to Contents with the words still there, then to the page it was opened from.
    viewer.pageBack();
    expect(el.querySelector<HTMLElement>(".cz-contents")!.hidden).toBe(false);
    expect(input.value).toBe("shared PLAN");
    expect(el.querySelectorAll(".cz-contents-part")).toHaveLength(1);
    viewer.pageBack();
    expect(shown(el)).toEqual(["start"]);
  });

  it("says when nothing is found, and closes on Escape", async () => {
    const { el } = await paged();
    click(button(el, "Contents"));
    const input = el.querySelector<HTMLInputElement>(".cz-contents input")!;
    input.value = "zebra";
    input.dispatchEvent(new Event("input"));
    expect(el.querySelectorAll(".cz-contents li")).toHaveLength(0);
    expect(el.querySelector<HTMLElement>(".cz-contents .cz-page-note")!.hidden).toBe(false);
    input.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    expect(el.querySelector<HTMLElement>(".cz-contents")!.hidden).toBe(true);
    expect(shown(el)).toEqual(["start"]);
  });

  it("finds accented words typed without accents or in split letters, as library search does", () => {
    const part = document.createElement("div");
    part.innerHTML = "<p>Kế hoạch ra mắt</p>";
    const index = indexPages([{ id: "a", title: "A", parts: ["x"] }], () => part);
    for (const q of ["Kế hoạch", "ke hoach", "Kế hoạch".normalize("NFD")]) expect(findInPages(index, q), q).toHaveLength(1);
  });

  it("shows the words around a find from one whole character to another", () => {
    const part = document.createElement("div");
    const text = `${"🇻🇳".repeat(30)} plan ${"🇻🇳".repeat(60)}`;
    part.innerHTML = `<p>${text}</p>`;
    const index = indexPages([{ id: "a", title: "A", parts: ["x"] }], () => part);
    for (const q of ["plan", "a"]) {
      const words = findInPages(index, q)[0]?.parts[0]?.excerpt ?? "";
      expect(words.replaceAll("🇻🇳", "").replaceAll("…", "").trim(), q).toBe("plan");
    }
  });

  it("returns to the link that was followed, and opens again with its words on Forward", async () => {
    const { el, viewer } = await paged();
    const input = el.querySelector<HTMLInputElement>(".cz-contents input")!;
    click(button(el, "Contents"));
    input.value = "shared";
    input.dispatchEvent(new Event("input"));
    click(el.querySelector(".cz-contents-part")!);
    viewer.pageBack();
    expect((document.activeElement as HTMLElement).dataset.go).toBe("plan/checks");
    viewer.pageBack();
    viewer.pressPage("contents");
    expect(input.value).toBe("shared");
    expect(el.querySelectorAll(".cz-contents-part")).toHaveLength(1);
  });
});

it("gives the triangle of a folded part and the arrow of a link no words for a screen reader", async () => {
  const { injectPagesStyles } = await import("./lazy/pages-dom.ts");
  injectPagesStyles(document);
  const css = document.getElementById("cz-pages-styles")!.textContent!;
  for (const sign of ["▸", "▾", " ›"]) expect(css).toContain(`content:"${sign}" / ""`);
});
