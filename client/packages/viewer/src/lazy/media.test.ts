import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { setLazyLoaders } from "../core.ts";
import type { MediaHost, Spot } from "../types.ts";
import {
  box,
  dialog,
  draw,
  file,
  gallery,
  has,
  installPictures,
  key,
  named,
  open,
  plate,
  pointer,
  press,
  shown,
  sizes,
  stage,
  swipe,
} from "../test/pictures.ts";
import { flush } from "../test/setup.ts";

beforeEach(installPictures);
afterEach(() => {
  document.body.replaceChildren();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const heading = () => {
  const [count, title] = shown().querySelector(".cz-over-details")!.children;
  return `${count!.textContent}${title!.textContent}`;
};
const spoken = () => shown().querySelector(".cz-visually-hidden")?.textContent;
const said = () => shown().querySelector(".cz-over-say")?.textContent;

describe("a tap on a picture", () => {
  it("keeps only icons above the picture and puts its details under More", async () => {
    await draw([gallery(2)]);
    await open(1);
    const head = shown().querySelector(".cz-over-head")!;
    expect(head.contains(named("Download picture"))).toBe(true);
    for (const b of [named("Fit"), named("Larger"), named("Smaller"), named("Close")]) {
      expect(b.querySelector("svg")).not.toBeNull();
      expect(b.textContent).toBe("");
    }
    const details = shown().querySelector(".cz-over-details")!;
    expect(details.closest("[hidden]")).not.toBeNull();
    await press(named("More"));
    expect(details.closest("[hidden]")).toBeNull();
    expect(details.textContent).toContain("2 of 2");
    expect(details.textContent).toContain("Shot 2");
    expect(details.textContent).toContain("Before and after");
    expect(details.textContent).toContain("g2.png");
  });

  it("opens a picture on a browser without ResizeObserver", async () => {
    vi.stubGlobal("ResizeObserver", undefined);
    await draw([{ index: 0, file: file("a.png") }]);
    await open();
    expect(shown().getAttribute("aria-label")).toBe("Picture: a.png");
  });

  it("opens it over the page and not in a new tab", async () => {
    const { opts } = await draw([{ index: 0, file: file("a.png") }]);
    await open();
    expect(shown().getAttribute("aria-label")).toBe("Picture: a.png");
    expect(shown().getAttribute("aria-modal")).toBe("true");
    expect(heading()).toBe("a.png");
    expect(plate().querySelector("img")?.src).toBe("https://files.test/a.png");
    expect(opts.openLink).not.toHaveBeenCalled();
  });

  it("keeps the description its agent gave it, for who can't see it", async () => {
    const value = [{ file: file("a.png"), alt: "The total above one form", caption: "After" }];
    await draw([{ index: 0, data: { template: "t", slots: [{ name: "shots", block: "gallery", label: "Shots", value }] } }]);
    await open();
    expect(shown().querySelector(".cz-over-details b")?.textContent).toBe("Shots");
    expect(shown().querySelector(".cz-over-details span")?.textContent).toBe("a.png");
    expect(plate().querySelector("img")?.alt).toBe("The total above one form");
  });

  it("opens with Enter and with Space, and the focus goes in and comes back", async () => {
    await draw([{ index: 0, file: file("a.png") }]);
    const img = document.querySelector<HTMLElement>(".cz-image img")!;
    expect([img.getAttribute("role"), img.getAttribute("aria-label"), img.tabIndex]).toEqual(["button", "Open picture: a.png", 0]);
    for (const k of ["Enter", " "]) {
      img.focus();
      expect((await key(k)).defaultPrevented).toBe(true);
      expect(document.activeElement).toBe(shown());
      await key("Escape");
      expect(dialog()).toBeNull();
      expect(document.activeElement).toBe(img);
    }
  });

  it("keeps its link when the code for it can't be loaded", async () => {
    setLazyLoaders({ chart: vi.fn(), diagram: vi.fn(), media: () => Promise.reject(new Error("offline")) });
    const { opts } = await draw([{ index: 0, file: file("a.png") }]);
    await open();
    expect(dialog()).toBeNull();
    expect(opts.openLink).toHaveBeenCalledWith("https://files.test/a.png");
  });

  it("opens its link where the host gives no place for it, as before", async () => {
    const { opts } = await draw([{ index: 0, file: file("a.png") }], undefined, { media: undefined as never });
    const img = document.querySelector<HTMLElement>(".cz-image img")!;
    expect(img.hasAttribute("role")).toBe(false);
    img.click();
    await flush();
    expect(dialog()).toBeNull();
    expect(opts.openLink).toHaveBeenCalledWith("https://files.test/a.png");
  });

  it("still means a spot while one is picked on the page", async () => {
    const { post } = await draw([{ index: 0, file: file("a.png") }]);
    const picked = post.pickSpot();
    const img = document.querySelector<HTMLElement>(".cz-image img")!;
    box(img.parentElement!, 0, 0, 100, 100);
    for (const type of ["pointerdown", "pointerup", "click"])
      img.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true, clientX: 50, clientY: 10 }));
    expect(await picked).toEqual({ attachment: 0, x: 0.5, y: 0.1 });
    await flush();
    expect(dialog()).toBeNull();
  });

  it("opens nothing once the post is gone, and what was open goes with it", async () => {
    let ready: (v: unknown) => void = () => undefined;
    const { openMedia } = await import("./media.ts");
    setLazyLoaders({ chart: vi.fn(), diagram: vi.fn(), media: () => new Promise((r) => (ready = r as never)) });
    const first = await draw([{ index: 0, file: file("a.png") }]);
    await open();
    first.post.destroy();
    ready({ openMedia });
    await flush();
    expect(dialog()).toBeNull();

    installPictures();
    const second = await draw([{ index: 0, file: file("a.png") }]);
    await open();
    expect(dialog()).not.toBeNull();
    second.post.destroy();
    expect(dialog()).toBeNull();
  });
});

describe("closing", () => {
  const ways: [string, () => Promise<unknown>][] = [
    ["X", () => press(named("Close"))],
    ["Esc", () => key("Escape")],
    ["a press beside the picture", () => press(stage())],
    ["a press beside the window", () => press(document.querySelector<HTMLElement>(".cz-over")!)],
    ["a swipe down", async () => swipe(plate(), [200, 100], [210, 300], 300)],
    ["a short quick swipe down", async () => swipe(plate(), [200, 100], [205, 150], 60)],
  ];
  it.each(ways)("%s", async (_, close) => {
    const onOpen = vi.fn();
    const done = vi.fn();
    await draw([{ index: 0, file: file("a.png") }], { onOpen, back: () => done });
    const img = await open();
    expect(onOpen.mock.calls).toEqual([[true]]);
    await close();
    expect(dialog()).toBeNull();
    expect(document.activeElement).toBe(img);
    expect(onOpen.mock.calls).toEqual([[true], [false]]);
    expect(done).toHaveBeenCalledTimes(1);
  });

  it("the host's Back", async () => {
    let back = () => undefined as void;
    await draw([{ index: 0, file: file("a.png") }], { back: (close) => ((back = close), () => undefined) });
    await open();
    back();
    expect(dialog()).toBeNull();
  });

  it("does not happen on a slow small move, or a press on the picture", async () => {
    await draw([{ index: 0, file: file("a.png") }]);
    await open();
    swipe(plate(), [200, 100], [200, 130], 900);
    await press(plate());
    expect(dialog()).not.toBeNull();
  });
});

describe("a gallery", () => {
  it("opens at the one that was pressed and turns with arrows and keys", async () => {
    await draw([gallery(3)]);
    await open(1);
    expect(shown().getAttribute("aria-label")).toBe("Picture 2 of 3: Shot 2");
    expect(heading()).toBe("2 of 3Before and after · g2.png");
    expect(shown().querySelector(".cz-over-cap")?.textContent).toBe("Shot 2");
    await press(named("Next"));
    expect(spoken()).toBe("Picture 3 of 3: Shot 3");
    expect(named("Next").disabled).toBe(true);
    await key("ArrowRight");
    expect(heading()).toContain("3 of 3");
    await key("ArrowLeft");
    await key("ArrowLeft");
    expect(heading()).toContain("1 of 3");
    expect(named("Previous").disabled).toBe(true);
    // The focus returns to the one that was seen last.
    await key("Escape");
    expect(document.activeElement).toBe(document.querySelectorAll("[data-opens]")[0]);
  });

  const swipes: [string, [number, number], [number, number], number, number, string][] = [
    ["a slow one to the left", [300, 300], [150, 300], 600, 6, "2 of 3"],
    ["a quick short one", [300, 300], [255, 300], 60, 2, "2 of 3"],
    ["a quick slanted one", [300, 300], [230, 380], 90, 2, "2 of 3"],
    ["one that sends no move at all", [300, 300], [220, 330], 70, 0, "2 of 3"],
    ["a slow one too short to mean it", [300, 300], [270, 300], 900, 4, "1 of 3"],
    ["one to the right at the first", [100, 300], [300, 300], 200, 4, "1 of 3"],
  ];
  it.each(swipes)("turns with a finger: %s", async (_, from, to, ms, moves, count) => {
    await draw([gallery(3)]);
    await open(0);
    swipe(plate(), from, to, ms, moves);
    await flush();
    expect(heading()).toContain(count);
  });

  it("does not turn with a mouse that drags", async () => {
    await draw([gallery(3)]);
    await open(0);
    swipe(plate(), [300, 300], [100, 300], 200, 4, "mouse");
    expect(heading()).toContain("1 of 3");
  });

  it("names both pictures of a before and after pair", async () => {
    const value = { before: { file: file("b.png") }, after: { file: file("a.png") }, caption: "The promo code" };
    await draw([{ index: 0, data: { template: "t", slots: [{ name: "s", block: "compare", label: "Checkout", value }] } }]);
    await open(1);
    expect(shown().getAttribute("aria-label")).toBe("Picture 2 of 2: After: The promo code");
  });

  it("opens the files of a post as one set, apart from its blocks", async () => {
    await draw([
      { index: 0, file: file("a.png") },
      { ...gallery(2), index: 1 },
      { index: 2, file: file("b.png") },
    ]);
    await open(3);
    expect(shown().getAttribute("aria-label")).toBe("Picture 2 of 2: b.png");
  });
});

describe("larger and smaller", () => {
  it("shows all of it first, and grows by keys, buttons, wheel, double tap and pinch", async () => {
    await draw([{ index: 0, file: file("a.png") }]);
    await open();
    const width = () => Math.round(parseFloat(plate().style.width));
    expect(width()).toBe(400);
    expect(named("Smaller").disabled).toBe(true);
    await key("+");
    expect(width()).toBe(600);
    await key("0");
    expect(width()).toBe(400);
    await press(named("Larger"));
    expect(named(/^Fit/).title).toBe("Fit, 75%");
    await press(named(/^Fit/));
    expect(width()).toBe(400);
    const wheel = new WheelEvent("wheel", { deltaY: -100, bubbles: true, cancelable: true });
    // happy-dom's own never has a key held.
    Object.defineProperty(wheel, "ctrlKey", { value: true });
    stage().dispatchEvent(wheel);
    expect(width()).toBeGreaterThan(1000);
    await key("0");

    for (const t of [0, 150]) {
      pointer("pointerdown", plate(), 100, 300, { t });
      pointer("pointerup", plate(), 100, 300, { t: t + 40 });
    }
    expect(width()).toBe(1000);
    // What was tapped stays under the finger.
    expect(plate().style.transform).toBe("translate(-150px,-75px)");
    await key("0");

    pointer("pointerdown", plate(), 150, 300, { id: 1 });
    pointer("pointerdown", plate(), 250, 300, { id: 2 });
    pointer("pointermove", plate(), 100, 300, { id: 1 });
    pointer("pointermove", plate(), 300, 300, { id: 2 });
    expect(width()).toBe(800);
    pointer("pointerup", plate(), 100, 300, { id: 1 });
    pointer("pointerup", plate(), 300, 300, { id: 2 });
    expect(dialog()).not.toBeNull();
  });

  it("keeps the wheel from the page below, moves a large picture and never shows past its edge", async () => {
    await draw([gallery(2)]);
    await open(0);
    await key("+");
    const wheel = new WheelEvent("wheel", { deltaX: 50, bubbles: true, cancelable: true });
    stage().dispatchEvent(wheel);
    expect(wheel.defaultPrevented).toBe(true);
    expect(plate().style.transform).toBe("translate(-150px,75px)");
    // A finger moves it too, and neither turns nor closes.
    swipe(plate(), [100, 300], [390, 320], 900);
    expect(plate().style.transform).toBe("translate(0px,75px)");
    expect(heading()).toContain("1 of 2");
  });

  it("goes on for a moment after a quick finger, unless less motion is wanted", async () => {
    const frame = vi.spyOn(window, "requestAnimationFrame").mockReturnValue(1);
    vi.stubGlobal("requestAnimationFrame", frame);
    sizes.set("tall.png", { w: 390, h: 4530 });
    await draw([{ index: 0, file: file("tall.png") }]);
    await open();
    swipe(plate(), [200, 500], [200, 300], 100);
    expect(frame).toHaveBeenCalled();
    await key("Escape");
    frame.mockClear();
    vi.spyOn(window, "matchMedia").mockReturnValue({ matches: true } as MediaQueryList);
    await open();
    swipe(plate(), [200, 500], [200, 300], 100);
    expect(frame).not.toHaveBeenCalled();
  });

  it("never draws a small picture larger than it is", async () => {
    sizes.set("icon.png", { w: 32, h: 32 });
    await draw([{ index: 0, file: file("icon.png") }]);
    await open();
    expect(plate().style.width).toBe("32px");
  });

  it("fits again when the screen turns", async () => {
    let turned = () => undefined as void;
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(f: () => void) {
          turned = f;
        }
        observe() {}
        disconnect() {}
      },
    );
    await draw([{ index: 0, file: file("a.png") }]);
    await open();
    box(stage(), 0, 0, 600, 300);
    turned();
    expect(plate().style.height).toBe("300px");
  });
});

describe("a tall screenshot", () => {
  beforeEach(async () => {
    sizes.set("page.png", { w: 1170, h: 4530 });
    sizes.set("long.png", { w: 1000, h: 9000 });
    await draw([{ index: 0, file: file("long.png") }]);
    await open();
  });

  it("opens as wide as the screen and scrolls; Fit shows all", async () => {
    expect(heading()).toBe("long.png1000 × 9000");
    expect(plate().style.width).toBe("400px");
    expect(plate().style.transform).toBe("translate(0px,0px)");
    await key("PageDown");
    expect(plate().style.transform).toBe("translate(0px,-540px)");
    await key("End");
    expect(plate().style.transform).toBe("translate(0px,-3000px)");
    expect(named(/^Fit/).closest(".cz-tall")).not.toBeNull();
    await press(named(/^Fit/));
    expect(plate().style.height).toBe("600px");
    expect(named(/^Fit/).closest(".cz-tall")).toBeNull();
  });

  it("scrolls with a finger, and closes by a swipe down only from its top", async () => {
    swipe(plate(), [200, 500], [200, 200], 900);
    expect(plate().style.transform).toBe("translate(0px,-300px)");
    swipe(plate(), [200, 100], [200, 300], 900);
    expect(dialog()).not.toBeNull();
    await key("Home");
    swipe(plate(), [200, 100], [200, 300], 900);
    expect(dialog()).toBeNull();
  });
});

it("a picture that would still be wide enough is shown whole", async () => {
  sizes.set("page.png", { w: 1170, h: 4530 });
  await draw([{ index: 0, file: file("page.png") }]);
  await open();
  expect(plate().style.height).toBe("600px");
});

describe("a picture that can't be loaded", () => {
  it("says so, keeps Comment, lets the others open, and tries again", async () => {
    sizes.set("g2.png", false);
    await draw([gallery(3)], { comment: () => Promise.resolve() });
    await open(0);
    await key("ArrowRight");
    const note = shown().querySelector('[role="alert"]');
    expect(note?.textContent).toBe(
      "This picture can't be loadedCheck your connection and try again. You can still open the others.Try again",
    );
    expect([named("Download picture").disabled, named("Comment").disabled]).toEqual([true, false]);
    await key("ArrowRight");
    expect(plate().querySelector("img")?.src).toContain("g3.png");
    await key("ArrowLeft");
    sizes.set("g2.png", { w: 800, h: 600 });
    await press(named("Try again"));
    await flush();
    expect(plate().querySelector("img")?.src).toContain("g2.png");
    expect(named("Download picture").disabled).toBe(false);
    expect(document.activeElement).toBe(shown());
  });

  it("says the same when the server gives no link", async () => {
    const { opts } = await draw([{ index: 0, file: file("a.png") }]);
    opts.resolveFile.mockRejectedValue(new Error("offline"));
    await open();
    expect(shown().querySelector('[role="alert"]')?.textContent).toBe(
      "This picture can't be loadedCheck your connection and try again.Try again",
    );
  });

  it("keeps the small copy the page has, and says that it is one", async () => {
    await draw([{ index: 0, file: file("a.png") }]);
    const img = document.querySelector<HTMLImageElement>(".cz-image img")!;
    img.src = "https://files.test/small.webp";
    Object.defineProperties(img, { naturalWidth: { value: 200 }, naturalHeight: { value: 150 } });
    sizes.set("a.png", false);
    await open();
    expect(plate().querySelector("img")?.src).toBe("https://files.test/small.webp");
    expect(said()).toContain("Only a small copy of this picture could be loaded.");
    expect(named("Download picture").disabled).toBe(true);
    expect(has("Try again")).toBe(true);
  });

  it("drops an answer that comes for a picture left behind", async () => {
    const { opts } = await draw([gallery(2)]);
    let late: (url: string) => void = () => undefined;
    opts.resolveFile.mockImplementationOnce(() => new Promise((r) => (late = r)));
    await open(0);
    await key("ArrowRight");
    late("https://files.test/g1.png");
    await flush();
    expect(plate().querySelector("img")?.src).toContain("g2.png");
  });
});

describe("Background", () => {
  it("turns the plate dark for a picture that is see-through, and is not there for a photo", async () => {
    // happy-dom has no canvas: whether the picture is see-through can't be known, so the button is there.
    await draw([
      { index: 0, file: file("logo.png") },
      { index: 1, file: file("photo.jpg", "image/jpeg") },
    ]);
    await open(0);
    await press(named("More"));
    await press(named("Background"));
    expect(plate().classList.contains("cz-dark")).toBe(true);
    await press(named("More"));
    expect(named("Background").getAttribute("aria-checked")).toBe("true");
    await key("Escape");
    await key("ArrowRight");
    expect([has("Copy picture"), has("Background"), has("More")]).toEqual([true, false, true]);
    await key("ArrowLeft");
    expect(plate().classList.contains("cz-dark")).toBe(false);
  });
});

describe("a video", () => {
  const post = [{ index: 0, file: file("checkout.mp4", "video/mp4") }];

  it("shows a play button on the page, and plays when it is pressed", async () => {
    await draw(post);
    const own = document.querySelector("video")!;
    expect(own.controls).toBe(false);
    expect(document.querySelector("[data-opens]")!.getAttribute("aria-label")).toBe("Play video: checkout.mp4");
    await open();
    expect(shown().getAttribute("aria-label")).toBe("Video: checkout.mp4");
    expect(heading()).toBe("Videocheckout.mp4 · 7.6 MB");
    const v = shown().querySelector("video")!;
    expect(v.controls).toBe(true);
    expect(v.play).toHaveBeenCalledTimes(1);
    v.currentTime = 14;
    await key("Escape");
    // A comment on this moment can still be made on the page.
    expect(own.currentTime).toBe(14);
    expect(v.pause).toHaveBeenCalled();
  });

  it("leaves its own keys to the player", async () => {
    await draw([...post, { index: 1, file: file("b.mp4", "video/mp4") }]);
    await open();
    shown().querySelector("video")!.focus();
    await key("ArrowRight");
    expect(heading()).toContain("1 of 2");
  });

  it("does not start by itself when it was only turned to", async () => {
    await draw([
      { index: 0, file: file("a.png") },
      { ...post[0]!, index: 1 },
    ]);
    await open(0);
    await key("ArrowRight");
    expect(shown().querySelector("video")!.play).not.toHaveBeenCalled();
  });

  it("plays on the page when the code for it can't be loaded", async () => {
    setLazyLoaders({ chart: vi.fn(), diagram: vi.fn(), media: () => Promise.reject(new Error("offline")) });
    await draw(post);
    await open();
    const own = document.querySelector("video")!;
    expect([own.controls, document.querySelector(".cz-play")]).toEqual([true, null]);
    expect(own.play).toHaveBeenCalled();
  });

  it("says when it can't be loaded", async () => {
    await draw(post);
    await open();
    shown().querySelector("video")!.dispatchEvent(new Event("error"));
    expect(shown().querySelector('[role="alert"]')?.textContent).toContain("This video can't be loaded");
  });

  it("comments on the moment it is at", async () => {
    const comment = vi.fn(() => Promise.resolve());
    await draw(post, { comment });
    await open();
    const v = shown().querySelector("video")!;
    v.currentTime = 14.2;
    v.dispatchEvent(new Event("timeupdate"));
    await press(named("Comment at 0:14"));
    expect(v.pause).toHaveBeenCalled();
    expect(comment).toHaveBeenCalledWith({ attachment: 0, time_ms: 14200 });
  });
});

describe("a comment on a spot", () => {
  /** A host whose comment is open until the test ends it. */
  function host() {
    let end = () => undefined as void;
    const comment = vi.fn((_: Spot) => new Promise<void>((r) => (end = r)));
    return { media: { comment } satisfies MediaHost, comment, end: () => end() };
  }

  it("is not asked for before Comment is pressed: a tap only looks", async () => {
    const h = host();
    await draw([gallery(2)], h.media);
    await open(0);
    swipe(plate(), [100, 200], [100, 200], 50, 0);
    expect(h.comment).not.toHaveBeenCalled();
    expect(has("Cancel")).toBe(false);
  });

  it("takes a tap as a pin, shows it while the words are written, and drops it after", async () => {
    const h = host();
    const { post } = await draw([gallery(2)], h.media);
    post.setMarkers([{ id: "r1", label: "1", spot: { attachment: 0 } }]);
    await open(1);
    await press(named("Comment"));
    expect(shown().querySelector(".cz-over-bar")!.textContent).toBe("Point at the spotWhole pictureCancel");
    expect(named("Comment").getAttribute("aria-pressed")).toBe("true");
    // The controls are under that line: the keyboard passes them by.
    const head = shown().querySelector(".cz-over-head")!;
    expect(head.hasAttribute("inert")).toBe(true);
    expect(document.activeElement).toBe(named("Whole picture"));
    named("Previous").focus();
    await key("Tab");
    expect(document.activeElement).toBe(named("Whole picture"));
    // The picture is 400 by 300 in the middle of a stage of 400 by 600.
    swipe(plate(), [100, 300], [102, 301], 50, 1);
    expect(h.comment).toHaveBeenCalledWith({ attachment: 0, block: "shots", quote: "Image 2: Shot 2", x: 0.255, y: 0.5033 });
    expect(plate().querySelector(".cz-new")!.textContent).toBe("2");
    expect(has("Cancel")).toBe(false);
    expect(head.hasAttribute("inert")).toBe(false);
    // Nothing turns under the words.
    await key("ArrowLeft");
    expect(heading()).toContain("2 of 2");
    h.end();
    await flush();
    expect(plate().querySelector(".cz-new")).toBeNull();
    expect(document.activeElement).toBe(named("Comment"));
  });

  it("takes a spot at the very edge as it was pointed at", async () => {
    const h = host();
    await draw([gallery(1)], h.media);
    await open();
    await press(named("Comment"));
    swipe(plate(), [400, 450], [400, 450], 50, 1);
    expect(h.comment.mock.calls[0]![0]).toMatchObject({ x: 1, y: 1 });
  });

  it("takes a drag as an area, also from right to left, and shows it as it grows", async () => {
    const h = host();
    await draw([gallery(1)], h.media);
    await open();
    await press(named("Comment"));
    pointer("pointerdown", plate(), 300, 400);
    pointer("pointermove", plate(), 100, 200);
    expect(plate().querySelector<HTMLElement>(".cz-pin-rect")!.style.width).toBe("50%");
    pointer("pointerup", plate(), 100, 200);
    expect(h.comment.mock.calls[0]![0]).toMatchObject({ x: 0.25, y: 0.1667, w: 0.5, h: 0.6667 });
  });

  it("two fingers still make it larger, and mark nothing", async () => {
    const h = host();
    await draw([gallery(1)], h.media);
    await open();
    await press(named("Comment"));
    pointer("pointerdown", plate(), 150, 300, { id: 1 });
    pointer("pointermove", plate(), 120, 300, { id: 1 });
    pointer("pointerdown", plate(), 250, 300, { id: 2 });
    pointer("pointermove", plate(), 350, 300, { id: 2 });
    pointer("pointerup", plate(), 350, 300, { id: 2 });
    pointer("pointerup", plate(), 120, 300, { id: 1 });
    expect(h.comment).not.toHaveBeenCalled();
    expect(parseFloat(plate().style.width)).toBeGreaterThan(400);
    expect(plate().querySelector(".cz-pin-rect")).toBeNull();
  });

  it("Whole picture asks without a spot, for the keyboard too", async () => {
    const h = host();
    await draw([gallery(2)], h.media);
    await open(0);
    await press(named("Comment"));
    expect(spoken()).toBe("With the keyboard, your comment is about the whole picture. Use a pointer to choose a spot.");
    await press(named("Whole picture"));
    expect(h.comment).toHaveBeenCalledWith({ attachment: 0, block: "shots", quote: "Image 1: Shot 1" });
  });

  it("Cancel and Esc give up the spot but keep the picture", async () => {
    const h = host();
    await draw([gallery(1)], h.media);
    await open();
    for (const give of [() => press(named("Cancel")), () => key("Escape")]) {
      await press(named("Comment"));
      expect(has("Cancel")).toBe(true);
      await give();
      expect(has("Cancel")).toBe(false);
      expect(dialog()).not.toBeNull();
    }
    expect(h.comment).not.toHaveBeenCalled();
  });

  it("is about the whole picture when that couldn't be loaded", async () => {
    sizes.set("g1.png", false);
    const h = host();
    await draw([gallery(1)], h.media);
    await open();
    await press(named("Comment"));
    expect(h.comment).toHaveBeenCalledWith({ attachment: 0, block: "shots", quote: "Image 1: Shot 1" });
  });

  it("is not offered where nobody would get it", async () => {
    await draw([gallery(1)]);
    await open();
    expect(has("Comment")).toBe(false);
    expect(has("Download picture")).toBe(true);
  });

  it("shows the ones there are; a tap on one closes the picture and opens it", async () => {
    const onMarkerClick = vi.fn();
    const { post } = await draw([gallery(2)], { back: () => () => Promise.resolve() }, { onMarkerClick });
    const pin = (id: string, quote: string, more: Partial<Spot> = {}) => ({
      id,
      label: id,
      spot: { attachment: 0, block: "shots", quote, x: 0.25, y: 0.5, ...more },
    });
    post.setMarkers([pin("1", "Image 1: Shot 1"), pin("2", "Image 2: Shot 2", { w: 0.1, h: 0.2 })]);
    await open(1);
    const pins = () => [...plate().querySelectorAll<HTMLElement>(".cz-pin")];
    expect(pins().map((p) => [p.textContent, p.style.getPropertyValue("--x")])).toEqual([["2", "25%"]]);
    expect(plate().querySelector<HTMLElement>(".cz-pin-rect")!.style.height).toBe("20%");
    // One that is sent while the picture is open is there at once.
    post.setMarkers([pin("2", "Image 2"), pin("3", "Image 2")]);
    expect(pins()).toHaveLength(2);
    await press(pins()[1]!);
    expect(dialog()).toBeNull();
    expect(onMarkerClick).toHaveBeenCalledWith("3");
  });

  it("shows a video's as moments", async () => {
    const onMarkerClick = vi.fn();
    const { post } = await draw([{ index: 0, file: file("a.mp4", "video/mp4") }], {}, { onMarkerClick });
    post.setMarkers([{ id: "r", label: "2", spot: { attachment: 0, time_ms: 14000 } }]);
    await open();
    const chip = shown().querySelector<HTMLElement>(".cz-chips button")!;
    expect(chip.textContent).toBe("2 · 0:14");
    await press(chip);
    expect(onMarkerClick).toHaveBeenCalledWith("r");
    expect(document.querySelector("video")!.currentTime).toBe(14);
  });

  it("counts in the whole of a before and after pair, as on the page", async () => {
    const h = host();
    const value = { before: { file: file("b.png") }, after: { file: file("a.png") } };
    const { post, el } = await draw(
      [{ index: 0, data: { template: "t", slots: [{ name: "s", block: "compare", label: "L", value }] } }],
      h.media,
    );
    box(el.querySelector(".cz-compare")!, 0, 0, 200, 200);
    box(el.querySelector(".cz-compare-before img")!, 0, 0, 200, 100);
    post.setMarkers([{ id: "r", label: "1", spot: { attachment: 0, block: "s", quote: "Before", x: 0.5, y: 0.25 } }]);
    await open(0);
    expect(plate().querySelector<HTMLElement>(".cz-pin")!.style.getPropertyValue("--y")).toBe("50%");
    await press(named("Comment"));
    swipe(plate(), [200, 300], [200, 300], 50, 0);
    expect(h.comment).toHaveBeenCalledWith({ attachment: 0, block: "s", quote: "Before", x: 0.5, y: 0.25 });
    await key("ArrowRight");
    h.end();
    await flush();
    await key("ArrowRight");
    expect(plate().querySelector(".cz-pin")).toBeNull();
  });
});

describe("the menu of an opened picture", () => {
  it("closes by Esc, Tab or a press beside it, which leave the picture open", async () => {
    await draw([gallery(2)]);
    await open(0);
    const expanded = () => named("More").getAttribute("aria-expanded");
    for (const leave of [() => key("Escape"), () => key("Tab"), () => press(shown().parentElement!)]) {
      await press(named("More"));
      expect(expanded()).toBe("true");
      await key("ArrowRight");
      expect(shown().getAttribute("aria-label")).toContain("1 of 2");
      await leave();
      expect(expanded()).toBe("false");
      expect(document.activeElement).toBe(named("More"));
    }
    await key("Escape");
    expect(dialog()).toBeNull();
  });
});

describe("the keyboard and a screen reader", () => {
  it("keeps the focus inside, in a circle", async () => {
    vi.stubGlobal("ClipboardItem", undefined);
    await draw([gallery(2)]);
    await open(0);
    const [first, last] = [named("Download picture"), named("Next")];
    last.focus();
    expect((await key("Tab")).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(first);
    await key("Tab", { shiftKey: true });
    expect(document.activeElement).toBe(last);
    // Between the two the browser does it.
    expect((await key("Tab", { shiftKey: true })).defaultPrevented).toBe(false);
  });

  it("gives its keys to nobody else, and takes none from a window on top of it", async () => {
    const page = vi.fn();
    document.addEventListener("keydown", page);
    await draw([gallery(2)]);
    await open(0);
    await key("ArrowRight");
    await key("j");
    expect(page).not.toHaveBeenCalled();
    const top = document.createElement("div");
    top.setAttribute("role", "dialog");
    top.setAttribute("aria-modal", "true");
    top.tabIndex = -1;
    document.body.append(top);
    top.focus();
    await key("Escape");
    expect(page).toHaveBeenCalledTimes(1);
    expect(heading()).toContain("2 of 2");
    top.remove();
    document.removeEventListener("keydown", page);
  });

  it("leaves the browser's own zoom keys alone", async () => {
    await draw([{ index: 0, file: file("a.png") }]);
    await open();
    expect((await key("+", { ctrlKey: true })).defaultPrevented).toBe(false);
    expect(plate().style.width).toBe("400px");
  });

  it("hides the host's page around it where it has a place of its own", async () => {
    const mount = document.createElement("main");
    const { post } = await draw([gallery(1)], { mount });
    const page = document.createElement("section");
    mount.append(page);
    document.body.append(mount);
    await open();
    expect(mount.contains(dialog())).toBe(true);
    expect(page.inert).toBe(true);
    post.destroy();
    expect(page.inert).toBe(false);
  });
});

describe("files that the viewer didn't draw", () => {
  it("open as a set, with a comment only where the file is an attachment", async () => {
    const comment = vi.fn(() => Promise.resolve());
    const { post } = await draw([], { comment });
    const img = document.createElement("img");
    img.tabIndex = 0;
    document.body.append(img);
    post.openFiles(
      [
        { file: file("a.png"), el: img, caption: "In the text", attachment: 4 },
        { file: file("b.png"), attachment: 5 },
      ],
      0,
    );
    await flush();
    expect(shown().getAttribute("aria-label")).toBe("Picture 1 of 2: In the text");
    await press(named("Comment"));
    await press(named("Whole picture"));
    expect(comment).toHaveBeenCalledWith({ attachment: 4 });
    await key("ArrowRight");
    expect(heading()).toBe("2 of 2b.png");
    await key("ArrowLeft");
    await key("Escape");
    expect(document.activeElement).toBe(img);
    post.openFiles([{ file: file("sent.png") }], 0);
    await flush();
    expect(has("Comment")).toBe(false);
  });
});

describe("Download and Share", () => {
  it("are the host's where it has its own", async () => {
    const save = vi.fn().mockResolvedValueOnce(undefined).mockResolvedValue("left");
    const send = vi.fn(() => Promise.reject(new Error("offline")));
    await draw([{ index: 0, file: file("a.png") }], { save, send });
    await open();
    await press(named("Download picture"));
    expect(save).toHaveBeenCalledWith(file("a.png"));
    expect(said()).toBe("Saved");
    await press(named("Download picture"));
    expect(said()).toBe("");
    await press(named("Share picture"));
    expect(said()).toBe("That didn't work. Check your connection and try again.");
    expect(has("Copy picture")).toBe(false);
  });

  it("say that the file is on its way, and don't get it twice", async () => {
    let got = () => undefined as void;
    const save = vi.fn(() => new Promise<void>((r) => (got = r)));
    await draw([{ index: 0, file: file("a.png") }], { save });
    await open();
    await press(named("Download picture"));
    await press(named("Download picture"));
    expect([said(), save.mock.calls.length]).toEqual(["Getting the file…", 1]);
    got();
    await flush();
    expect(said()).toBe("Saved");
  });

  it("hand the file itself to the browser, and ask for one more press when it wants that", async () => {
    const share = vi
      .fn()
      .mockRejectedValueOnce(Object.assign(new Error(), { name: "NotAllowedError" }))
      .mockResolvedValue(undefined);
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("bytes")),
    );
    Object.assign(navigator, { canShare: () => true, share });
    await draw([{ index: 0, file: file("a.png") }]);
    await open();
    await press(named("Share picture"));
    await flush();
    expect(said()).toBe("The file is ready. Press Share once more.");
    await press(named("Share picture"));
    expect(fetch).toHaveBeenCalledTimes(1);
    expect((share.mock.lastCall![0] as { files: File[] }).files[0]!.name).toBe("a.png");
    expect(said()).toBe("");
    delete (navigator as Partial<Navigator>).canShare;
  });

  it("offer Copy picture where the browser hands over no files, and neither where it can't copy", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("bytes")),
    );
    await draw([{ index: 0, file: file("a.png") }]);
    vi.stubGlobal("ClipboardItem", undefined);
    await open();
    expect([has("Share picture"), has("Copy picture"), has("Download picture")]).toEqual([false, false, true]);
    await key("Escape");
    vi.stubGlobal("ClipboardItem", class {});
    const write = vi.spyOn(navigator.clipboard, "write").mockResolvedValueOnce(undefined).mockRejectedValue(new Error("no"));
    await open();
    await press(named("Copy picture"));
    expect(write).toHaveBeenCalled();
    expect(said()).toBe("Picture copied");
    await press(named("Copy picture"));
    expect(said()).toBe("Your browser didn't let Cadenza copy it. Download it instead.");
  });
});
