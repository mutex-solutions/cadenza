import { beforeEach, describe, expect, it, vi } from "vitest";
import type { CommentPlace } from "@cadenza/app-state";
import { commentHeadings } from "./comment-buttons.ts";
import { renderAttachment, renderPost, setLazyLoaders } from "./core.ts";
import { openPages } from "./lazy/pages.ts";
import { indexPages } from "./lazy/pages-find.ts";
import { pagesOf } from "@cadenza/app-state";
import { bootPage } from "./page.ts";
import { BUILTINS, extraBlocks, md, pagedView, ref, slotAttachment, templateAttachment, toView } from "./test/fixtures.ts";
import { flush, installIO, options } from "./test/setup.ts";
import type { AttachmentView, CommentsHost, Marker, Spot, View, ViewerOptions } from "./types.ts";

const never = () => new Promise<never>(() => undefined);

beforeEach(() => {
  document.body.innerHTML = "";
  installIO(true);
  setLazyLoaders({ chart: never, diagram: never });
});

function draw(atts: AttachmentView[], host: Partial<CommentsHost> = {}, over: Partial<ViewerOptions> = {}) {
  const open = vi.fn<(place: CommentPlace) => void>();
  const el = document.createElement("div");
  document.body.append(el);
  const viewer = renderPost(el, atts, options({ comments: { open, ...host }, ...over }));
  return { el, viewer, open };
}

const buttons = (el: Element) => [...el.querySelectorAll<HTMLButtonElement>("button.cz-comment")];
const names = (el: Element) => buttons(el).map((b) => b.getAttribute("aria-label"));
const pin = (id: string, spot: Spot): Marker => ({ id, spot, label: id });
/** Points at an element of a post. */
function press({ el, viewer }: ReturnType<typeof draw>, on: string): Promise<Spot | null> {
  const picked = viewer.pickSpot();
  const target = el.querySelector(on)!;
  for (const type of ["pointerdown", "pointerup"]) target.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true }));
  return picked;
}
const file = (path: string, type: string, index = 0): AttachmentView => ({ index, file: ref(path, type) }) as AttachmentView;

describe("the comment button of a block", () => {
  const values = new Map<string, { label: string; value: unknown }>();
  for (const view of [...BUILTINS.map(toView), extraBlocks])
    for (const s of view.slots) if (!values.has(s.block)) values.set(s.block, { label: s.label, value: s.value });

  it.each([
    "text",
    "callout",
    "checklist",
    "list",
    "image",
    "gallery",
    "compare",
    "video",
    "chart",
    "table",
    "metrics",
    "code",
    "diff",
    "diagram",
    "file",
    "webpage",
    "links",
    "choices",
  ])("is right after the title of a %s block, and opens that part", async (block) => {
    const { value } = values.get(block) ?? { value: md("x") };
    const { el, open } = draw([slotAttachment(block, value, "part", "Numbers")]);
    await flush();
    expect(names(el)).toEqual(["Comment on Numbers"]);
    const [b] = buttons(el);
    expect(b!.previousElementSibling!.tagName).toBe("H3");
    expect(b!.previousElementSibling!.textContent).toBe("Numbers");
    b!.click();
    expect(open).toHaveBeenCalledExactlyOnceWith({ label: "Numbers", spot: { attachment: 0, block: "part" } });
    expect(document.activeElement).toBe(b);
  });

  it("covers the kinds of blocks the built-in templates use", () => {
    expect(values.size).toBeGreaterThanOrEqual(16);
  });

  it("says how many comments the part has, also those on a line or a point, and goes back when they go", () => {
    const { el, viewer } = draw([templateAttachment(toView(BUILTINS.find((t) => t.name === "bug-fix")!))]);
    const of = (slot: string) => el.querySelector(`[data-slot="${slot}"] > .cz-comment`)!;
    viewer.setMarkers([
      pin("1", { attachment: 0, block: "proof", line: 2 }),
      pin("2", { attachment: 0, block: "proof" }),
      pin("3", { attachment: 0, block: "cause", quote: "bytes" }),
    ]);
    expect(of("proof").getAttribute("aria-label")).toBe("2 comments on Proof");
    expect(of("proof").textContent).toBe("2");
    expect(of("cause").getAttribute("aria-label")).toBe("1 comment on Cause");
    expect(of("symptom").getAttribute("aria-label")).toBe("Comment on Symptom");
    // The number stands for the comments on the part as a whole; one on a line keeps its pin there.
    expect([...el.querySelectorAll(".cz-marker")].map((m) => m.textContent)).toEqual(["1"]);
    viewer.setMarkers([]);
    expect(of("proof").getAttribute("aria-label")).toBe("Comment on Proof");
    expect(of("proof").classList.contains("cz-commented")).toBe(false);
  });

  it("leaves the text of the block out of a spot's quote", async () => {
    const { el, viewer } = draw([slotAttachment("text", md("Two tests fail"), "sum", "Summary")]);
    viewer.setMarkers([pin("1", { attachment: 0, block: "sum" })]);
    const picked = viewer.pickSpot();
    const target = el.querySelector(".cz-md p")!;
    for (const type of ["pointerdown", "pointerup"]) target.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true }));
    expect(await picked).toEqual({ attachment: 0, block: "sum", quote: "Two tests fail" });
  });

  it("leaves the number on a line of its own, and at a heading of the text, out of a spot's quote", async () => {
    const slots = ["one", "two"].map((name) => ({ name, block: "text", label: `P / ${name}`, value: md(name) }));
    setLazyLoaders({ chart: never, diagram: never, pages: async () => ({ openPages }) });
    const pages = draw(
      [templateAttachment({ template: "@pages", slots, pages: [{ id: "p", title: "P", slots: ["one", "two"] }] })],
      {},
      { pages: {} },
    );
    await flush();
    pages.viewer.setMarkers([pin("1", { attachment: 0, block: "two" })]);
    expect(await press(pages, '[data-slot="two"] .cz-md p')).toEqual({ attachment: 0, block: "two", quote: "two" });

    const headed = draw([slotAttachment("text", { md: "", html: "<h2>Plan</h2><p>Monday</p>" }, "t", "Text")]);
    headed.viewer.countHeadings({ Plan: 3 });
    expect(await press(headed, ".cz-md p")).toEqual({ attachment: 0, block: "t", quote: "PlanMonday" });
  });

  it("leaves the number of a pin out of the quote of a line of code", async () => {
    const drawn = draw([slotAttachment("code", { language: "go", code: "a := 1\nb := 2" }, "c", "Code")]);
    drawn.viewer.setMarkers([pin("7", { attachment: 0, block: "c", line: 1 })]);
    expect(drawn.el.querySelector(".cz-line .cz-marker")).not.toBeNull();
    expect(await press(drawn, '.cz-line[data-line="1"] .cz-line-text')).toMatchObject({ line: 1, quote: "a := 1" });
  });

  it("does nothing while a spot is picked", () => {
    const { el, viewer, open } = draw([slotAttachment("text", md("x"))]);
    void viewer.pickSpot();
    buttons(el)[0]!.click();
    expect(open).not.toHaveBeenCalled();
    expect(document.getElementById("cz-viewer-styles")!.textContent).toContain(".cz-picking .cz-comment{visibility:hidden}");
    viewer.cancelPick();
  });

  it("tells two parts with the same title apart", () => {
    const { el } = draw([slotAttachment("text", md("x"), "a", "Notes", 0), slotAttachment("text", md("y"), "a", "Notes", 1)]);
    expect(names(el)).toEqual(["Comment on Notes (attachment 1)", "Comment on Notes (attachment 2)"]);
  });
});

describe("the comment button of a file", () => {
  it("is on the line of a PDF, before the place of an error", () => {
    const { el, open } = draw([file("offer-lan.pdf", "application/pdf")]);
    const [b] = buttons(el);
    expect(names(el)).toEqual(["Comment on offer-lan.pdf"]);
    expect(b!.parentElement!.className).toBe("cz-file");
    expect(b!.nextElementSibling!.className).toBe("cz-file-status");
    b!.click();
    expect(open).toHaveBeenCalledWith({ label: "offer-lan.pdf", spot: { attachment: 0 } });
  });

  it("is on the line under a web page, which shows for it alone", async () => {
    const { el } = draw([file("report.html", "text/html")]);
    await flush();
    expect(buttons(el)[0]!.parentElement!.className).toBe("cz-page-line");
  });

  it("is on the card of a text or table file, beside a video's download, and on a line under a picture", () => {
    const { el } = draw([
      file("notes.md", "text/markdown", 0),
      file("rows.csv", "text/csv", 1),
      file("demo.mp4", "video/mp4", 2),
      file("shot.webp", "image/webp", 3),
    ]);
    expect(buttons(el).map((b) => b.parentElement!.className)).toEqual(["cz-file", "cz-file", "cz-video-bar", "cz-comment-line"]);
  });
});

describe("where there is no comment button", () => {
  it("is without the host's option, for one attachment alone, and on a public page", () => {
    const att = slotAttachment("text", md("x"));
    const { el, viewer } = draw([att], {}, { comments: undefined } as never);
    viewer.setMarkers([pin("1", { attachment: 0, block: "s" })]);
    expect(buttons(el)).toEqual([]);
    expect(el.querySelectorAll("h3 .cz-marker")).toHaveLength(1);
    expect(buttons(renderAttachment(att, options({ comments: { open: vi.fn() } })))).toEqual([]);

    document.body.innerHTML =
      `<div id="cz-view" data-base="/p/abc" hidden></div><script type="application/json" id="cz-post">` +
      `${JSON.stringify([att])}</script><div id="cz-fallback"></div>`;
    bootPage(document, renderPost);
    expect(document.querySelector("#cz-view .cz-slot")).not.toBeNull();
    expect(buttons(document.body)).toEqual([]);
  });

  it("is on a part nobody commented on, for someone who only reads", () => {
    const { el, viewer, open } = draw(
      [templateAttachment({ template: "t", slots: ["a", "b"].map((n) => ({ name: n, block: "text", label: n, value: md(n) })) })],
      { readOnly: () => true, hint: () => true },
    );
    const visible = () => buttons(el).filter((b) => !b.hidden);
    expect(visible()).toEqual([]);
    viewer.setMarkers([pin("1", { attachment: 0, block: "b" })]);
    expect(visible().map((b) => b.getAttribute("aria-label"))).toEqual(["1 comment on b"]);
    visible()[0]!.click();
    expect(open).toHaveBeenCalledOnce();
  });

  it.each([false, true])("shows the phone's design review with readOnly set to %s", (readOnly) => {
    const review = toView(BUILTINS.find((t) => t.name === "design-review")!);
    // The phone calls viewer.js from JavaScript with a flag, not the web app's callback.
    const { el, viewer } = draw([templateAttachment(review)], { readOnly } as unknown as Partial<CommentsHost>);
    expect(el.querySelector("h3")!.textContent).toBe("Mockups");
    expect(el.querySelector(".cz-gallery img")).not.toBeNull();
    const [button] = buttons(el);
    expect(button!.hidden).toBe(readOnly);
    viewer.setMarkers([pin("1", { attachment: 0, block: "mockups" })]);
    expect(button!.hidden).toBe(false);
    expect(button!.getAttribute("aria-label")).toBe("1 comment on Mockups");
  });

  it("comes and goes when what you may do changes while you read", () => {
    let reads = true;
    const { el, viewer } = draw([slotAttachment("text", md("x"), "a", "A")], { readOnly: () => reads });
    const [b] = buttons(el);
    expect(b!.hidden).toBe(true);
    reads = false;
    viewer.setMarkers([]);
    expect(b!.hidden).toBe(false);
    reads = true;
    viewer.setMarkers([]);
    expect(b!.hidden).toBe(true);
  });
});

describe("the hint", () => {
  it("says how many comments there are, not which number the part has", () => {
    const { el, viewer } = draw([slotAttachment("text", md("x"), "a", "A")], { hint: () => true });
    viewer.setMarkers([pin("1", { attachment: 0, block: "a" })]);
    expect(buttons(el)[0]!.textContent).toBe("1 comment");
    viewer.setMarkers([pin("1", { attachment: 0, block: "a" }), pin("2", { attachment: 0, block: "a" })]);
    expect(buttons(el)[0]!.textContent).toBe("2 comments");
    buttons(el)[0]!.click();
    expect(buttons(el)[0]!.textContent).toBe("2");
  });

  const two: View = { template: "t", slots: ["a", "b"].map((n) => ({ name: n, block: "text", label: n, value: md(n) })) };
  it("spells Comment on the first button, until any of them is pressed", () => {
    const { el } = draw([templateAttachment(two)], { hint: () => true });
    expect(buttons(el).map((b) => b.textContent)).toEqual(["Comment", ""]);
    expect(names(el)).toEqual(["Comment on a", "Comment on b"]);
    buttons(el)[1]!.click();
    expect(el.querySelector(".cz-comment-say")).toBeNull();
  });

  it("says the number too when the first part has comments already", () => {
    const { el, viewer } = draw([templateAttachment(two)], { hint: () => true });
    viewer.setMarkers([pin("1", { attachment: 0, block: "a" })]);
    expect(buttons(el).map((b) => b.textContent)).toEqual(["1 comment", ""]);
    buttons(el)[1]!.click();
    expect(buttons(el).map((b) => b.textContent)).toEqual(["1", ""]);
  });

  it("is not there without being asked for", () => {
    expect(buttons(draw([templateAttachment(two)]).el).map((b) => b.textContent)).toEqual(["", ""]);
  });
});

describe("a post with pages", () => {
  const folded = (el: HTMLElement) => el.querySelector<HTMLElement>('.cz-slot[data-slot="checks"]')!;
  async function paged(view: View = pagedView) {
    setLazyLoaders({ chart: never, diagram: never, pages: async () => ({ openPages }) });
    const drawn = draw([templateAttachment(view)], {}, { pages: {} });
    await flush();
    return drawn;
  }

  it("keeps each part's button, on the page's title for a part without a heading", async () => {
    const { el, viewer } = await paged();
    expect(names(el)).toEqual([
      "Comment on Page Review",
      "Comment on Build order, page Plan",
      "Comment on How we check, page Plan",
      "Comment on Link rules, page Sharing",
    ]);
    expect(buttons(el)[0]!.previousElementSibling!.className).toBe("cz-page-title");
    viewer.setMarkers([pin("1", { attachment: 0, block: "intro" }), pin("2", { attachment: 0, block: "checks" })]);
    expect(names(el)[0]).toBe("1 comment on Page Review");
    expect(names(el)[2]).toBe("1 comment on How we check, page Plan");
    expect(el.querySelector(".cz-marker")).toBeNull();
  });

  it("leaves the button beside a folded heading, outside the button that opens it", async () => {
    const { el } = await paged();
    expect(folded(el).classList.contains("cz-folded")).toBe(true);
    expect(folded(el).querySelector(":scope > .cz-comment")).not.toBeNull();
    expect(document.getElementById("cz-pages-styles")?.textContent ?? document.head.textContent).toContain(
      ".cz-folded>:not(h3,.cz-comment)",
    );
  });

  it("gives a second part without a heading a line of its own", async () => {
    const slots = ["one", "two"].map((name) => ({ name, block: "text", label: `P / ${name}`, value: md(name) }));
    const { el, open } = await paged({ template: "@pages", slots, pages: [{ id: "p", title: "P", slots: ["one", "two"] }] });
    expect(buttons(el).map((b) => b.parentElement!.className)).toEqual(["cz-page", "cz-comment-line"]);
    buttons(el)[1]!.click();
    expect(open.mock.calls[0]![0].spot).toEqual({ attachment: 0, block: "two" });
  });

  it("is not found by Find", async () => {
    const { el, viewer } = await paged();
    viewer.setMarkers([pin("1", { attachment: 0, block: "steps" })]);
    const index = indexPages(pagesOf(pagedView), (n) => el.querySelector<HTMLElement>(`.cz-slot[data-slot="${n}"]`) ?? undefined);
    expect(index[1]!.parts[0]).toMatchObject({ heading: "Build order", text: "Set the rules" });
  });
});

describe("a text without blocks", () => {
  function text(html: string, whole = false, host: Partial<CommentsHost> = {}) {
    const el = document.createElement("div");
    el.innerHTML = html;
    document.body.append(el);
    const open = vi.fn<(place: CommentPlace) => void>();
    return { el, open, made: commentHeadings(el, { open, ...host }, whole) };
  }

  it("has the button at each heading, which a screen reader hears without it", () => {
    const { el, open, made } = text(
      "<h2>Release notes</h2><p>a</p><h3>Checks</h3><p>b</p><h3>Checks</h3><h3> </h3><blockquote><h2>No</h2></blockquote>",
    );
    expect(made.labels).toEqual(["Release notes", "Checks", "Checks (2)"]);
    expect(names(el)).toEqual(["Comment on Release notes", "Comment on Checks", "Comment on Checks (2)"]);
    expect(el.querySelector("h2")!.getAttribute("aria-label")).toBe("Release notes");
    buttons(el)[2]!.click();
    expect(open).toHaveBeenCalledWith({ label: "Checks (2)" });
    made.show({ Checks: 2, constructor: 3 });
    expect(names(el)).toEqual(["Comment on Release notes", "2 comments on Checks", "Comment on Checks (2)"]);
  });

  it("without a heading has one for all of it, only where nothing else can be commented on", () => {
    expect(names(text("<p>Only words</p>").el)).toEqual([]);
    const { el, open, made } = text("<p>Only words</p>", true);
    expect(names(el)).toEqual(["Comment on the text"]);
    buttons(el)[0]!.click();
    expect(open).toHaveBeenCalledWith({ label: "" });
    made.show({ "": 1 });
    expect(names(el)).toEqual(["1 comment on the text"]);
  });

  it("is as it was once the buttons are removed", () => {
    for (const html of ["<h2>One</h2><p>a</p>", "<p>Only words</p>"]) {
      const { el, made } = text(html, true);
      made.remove();
      expect(el.innerHTML.replace(' class=""', "")).toBe(html);
    }
  });

  it("says Comment once, on the first heading", () => {
    const { el } = text("<h2>One</h2><h2>Two</h2>", false, { hint: () => true });
    expect(buttons(el).map((b) => b.textContent)).toEqual(["Comment", ""]);
  });
});

describe("a post that is only a Markdown file", () => {
  const html = "<h2>Release notes</h2><p>a</p><h2>Promo codes</h2><p>b</p>";
  const note = (value = { md: "", html }) => slotAttachment("text", value, "text", "Text");

  it("has a button at each heading beside the one for all of it, which count their comments", () => {
    const { el, viewer, open } = draw([note()], { hint: () => true });
    expect(names(el)).toEqual(["Comment on Text", "Comment on Release notes", "Comment on Promo codes"]);
    expect(buttons(el).map((b) => b.textContent)).toEqual(["Comment", "", ""]);
    viewer.setMarkers([pin("1", { attachment: 0, block: "text" })]);
    viewer.countHeadings({ "Promo codes": 2 });
    expect(names(el)).toEqual(["1 comment on Text", "Comment on Release notes", "2 comments on Promo codes"]);
    buttons(el)[2]!.click();
    expect(open).toHaveBeenCalledExactlyOnceWith({ label: "Promo codes" });
  });

  it("names its headings apart from those of the text above it", () => {
    expect(names(draw([note()], { taken: ["Promo codes"] }).el)).toContain("Comment on Promo codes (2)");
  });

  it("is no different when it is one part of several, or has no headings", () => {
    expect(names(draw([note(), file("a.pdf", "application/pdf", 1)]).el)).toEqual(["Comment on Text", "Comment on a.pdf"]);
    expect(names(draw([note(md("only words"))]).el)).toEqual(["Comment on Text"]);
  });
});
