import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ActionBar, type Act } from "./media-actions.ts";

const ALL: Act[] = ["download", "send", "comment", "copy", "background"];
let bar: ActionBar;
let run: Record<Act, ReturnType<typeof vi.fn<() => void>>>;

/** A row that has room for so many buttons, with these actions in it. */
function show(room: number, acts: Act[]): void {
  Object.defineProperty(bar.el, "clientWidth", { configurable: true, value: room * 56 + 16 });
  for (const act of ALL) bar.set(act, { name: `Do ${act}`, shown: acts.includes(act) });
  bar.fit();
}
const names = (list: Iterable<Element>) =>
  [...list].flatMap((b) => ((b as HTMLElement).hidden ? [] : [b.getAttribute("aria-label") ?? b.textContent]));
const inRow = () => names(bar.el.querySelectorAll(":scope > button"));
const inMenu = () => names(bar.el.querySelectorAll("[role=menu] button"));
const button = (name: string) => bar.el.querySelector<HTMLButtonElement>(`[aria-label="${name}"]`)!;
const focused = () => document.activeElement?.textContent;

beforeEach(() => {
  run = Object.fromEntries(ALL.map((act) => [act, vi.fn<() => void>()])) as typeof run;
  bar = new ActionBar(document, run);
  document.body.replaceChildren(bar.el);
  vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(56);
});
afterEach(() => vi.restoreAllMocks());

it("shows signs with a name for a screen reader and the same words as a hint", () => {
  show(6, ["download", "send", "comment"]);
  expect(inRow()).toEqual(["Do download", "Do send", "Do comment"]);
  const hint = button("Do send").querySelector("span")!;
  expect([hint.textContent, hint.getAttribute("aria-hidden")]).toEqual(["Do send", "true"]);
  button("Do send").click();
  expect(run.send).toHaveBeenCalledTimes(1);
});

it("has Copy picture and Background only in the menu", () => {
  show(6, ALL);
  expect(inRow()).toEqual(["Do download", "Do send", "Do comment", "More"]);
  expect(inMenu()).toEqual(["Do copy", "Do background"]);
});

it("puts what doesn't fit into the menu, and takes it back when there is room", () => {
  show(3, ALL);
  expect(inRow()).toEqual(["Do send", "Do comment", "More"]);
  expect(inMenu()).toEqual(["Do download", "Do copy", "Do background"]);
  show(2, ["download", "send", "comment"]);
  expect([inRow(), inMenu()]).toEqual([
    ["Do comment", "More"],
    ["Do download", "Do send"],
  ]);
  show(3, ["download", "send", "comment"]);
  expect([inRow(), inMenu()]).toEqual([["Do download", "Do send", "Do comment"], []]);
});

it("keeps the focus when the button that has it goes into the menu", () => {
  show(4, ALL);
  button("Do download").focus();
  show(3, ALL);
  expect(document.activeElement).toBe(button("More"));
  show(1, ALL);
  bar.focusComment();
  expect(document.activeElement).toBe(button("More"));
});

it("opens the menu at its first entry, goes round with the arrows and gives the focus back", () => {
  show(2, ALL);
  button("More").click();
  expect([bar.open, button("More").getAttribute("aria-expanded"), focused()]).toEqual([true, "true", "Do download"]);
  const at = (key: string) => (bar.key(key), focused());
  expect([at("ArrowDown"), at("End"), at("ArrowDown"), at("ArrowUp"), at("Home")]).toEqual([
    "Do send",
    "Do background",
    "Do download",
    "Do background",
    "Do download",
  ]);
  expect(bar.key("Enter")).toBe(false);
  bar.key("Escape");
  expect([bar.open, document.activeElement]).toEqual([false, button("More")]);
});

it("does what was picked and closes", () => {
  show(6, ALL);
  button("More").click();
  (document.activeElement as HTMLElement).click();
  expect(run.copy).toHaveBeenCalledTimes(1);
  expect(bar.open).toBe(false);
});

it("skips an entry that can't be used yet", () => {
  show(6, ALL);
  bar.set("copy", { name: "Do copy", shown: true, disabled: true });
  button("More").click();
  expect(focused()).toBe("Do background");
});
