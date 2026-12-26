// Presses as a browser sends them: the stage holds the pointer, so where it goes up and the click are the stage's.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { dialog, draw, file, gallery, installPictures, key, named, open, plate, pointer, press, stage } from "../test/pictures.ts";
import { flush } from "../test/setup.ts";

beforeEach(installPictures);
afterEach(() => {
  document.body.replaceChildren();
  vi.restoreAllMocks();
});

const picture = () => plate().querySelector("img")!;
function tap(on: Element, { type = "mouse", t = 0, detail = 1, x = 100, y = 300 } = {}): void {
  pointer("pointerdown", on, x, y, { type, t });
  pointer("pointerup", stage(), x, y, { type, t: t + 40 });
  stage().dispatchEvent(new MouseEvent("click", { bubbles: true, clientX: x, clientY: y, detail }));
}

it("a mouse's press on the picture leaves it open, one beside it closes it", async () => {
  await draw([gallery(2)]);
  await open();
  tap(picture());
  expect(dialog()).not.toBeNull();
  tap(stage(), { t: 5000 });
  expect(dialog()).toBeNull();
});

for (const type of ["mouse", "touch"])
  it(`twice on the picture makes it larger there: ${type}`, async () => {
    await draw([gallery(2)]);
    await open();
    tap(picture(), { type });
    tap(picture(), { type, t: 150, detail: 2 });
    expect(plate().style.width).toBe("1000px");
    expect(dialog()).not.toBeNull();
  });

it("the second press of a double click that opened it doesn't close it", async () => {
  await draw([gallery(2)]);
  await open();
  tap(stage(), { detail: 2 });
  expect(dialog()).not.toBeNull();
  document.querySelector(".cz-over")!.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 2 }));
  expect(dialog()).not.toBeNull();
});

it("stays open under the words for a spot pointed at with a mouse", async () => {
  const comment = vi.fn(() => new Promise<void>(() => undefined));
  await draw([gallery(2)], { comment });
  await open();
  await press(named("Comment"));
  tap(picture());
  await flush();
  expect(comment).toHaveBeenCalledTimes(1);
  expect(dialog()).not.toBeNull();
});

it("More without actions focuses the details and Shift+Tab returns to More", async () => {
  await draw([{ index: 0, file: file("shore.jpg", "image/jpeg") }]);
  await open();
  await press(named("More"));
  const details = document.querySelector(".cz-over-details");
  expect(document.activeElement).toBe(details);
  expect(details?.textContent).toContain("shore.jpg");
  await key("Tab", { shiftKey: true });
  expect(document.activeElement).toBe(named("More"));
  expect(details?.closest("[hidden]")).not.toBeNull();
});

it("a long caption under More can be reached and scrolled with the keyboard", async () => {
  vi.spyOn(Element.prototype, "scrollHeight", "get").mockReturnValue(200);
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(100);
  await draw([gallery(2)]);
  await open();
  await press(named("More"));
  expect(document.activeElement).toBe(named("Background"));
  await key("ArrowDown");
  expect(document.activeElement).toBe(document.querySelector(".cz-over-details"));
  expect((await key("ArrowDown")).defaultPrevented).toBe(false);
  expect((await key("PageDown")).defaultPrevented).toBe(false);
  await key("ArrowUp");
  expect(document.activeElement).toBe(named("Background"));
  await key("Tab");
  expect(document.activeElement).toBe(named("More"));
});

it("a tap that said a spot sends no click after it, which would close the window for the words; others do", async () => {
  await draw([gallery(1)], { comment: () => new Promise(() => undefined) });
  await open();
  const lifted = () => {
    const e = new Event("touchend", { bubbles: true, cancelable: true });
    picture().dispatchEvent(e);
    return e.defaultPrevented;
  };
  const touch = (t: number) => {
    pointer("pointerdown", picture(), 100, 300, { t });
    pointer("pointerup", stage(), 100, 300, { t: t + 40 });
  };
  touch(0);
  expect(lifted()).toBe(false);
  await press(named("Comment"));
  touch(5000);
  expect(lifted()).toBe(true);
  touch(9000);
  expect(lifted()).toBe(false);
});
