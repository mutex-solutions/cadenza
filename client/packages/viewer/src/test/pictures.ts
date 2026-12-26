import { vi } from "vitest";
import { renderPost, setLazyLoaders } from "../core.ts";
import { openMedia } from "../lazy/media.ts";
import type { AttachmentView, FileRef, MediaHost, PostViewer, ViewerOptions } from "../types.ts";
import { flush, installIO, options } from "./setup.ts";

const never = () => new Promise<never>(() => undefined);

/** Pictures by name: their size, or false for one that can't be loaded. Any other is 800 by 600. */
export const sizes = new Map<string, { w: number; h: number } | false>();

/** An Image that knows at once whether it loads, by the name in its address. */
class FakeImage {
  onload?: () => void;
  onerror?: () => void;
  naturalWidth = 0;
  naturalHeight = 0;
  set src(url: string) {
    const size = sizes.get(url.split("/").pop() ?? "") ?? (sizes.has(url.split("/").pop() ?? "") ? false : { w: 800, h: 600 });
    if (size) Object.assign(this, { naturalWidth: size.w, naturalHeight: size.h });
    queueMicrotask(() => (size ? this.onload?.() : this.onerror?.()));
  }
}

/** The room a picture has in these tests. */
export const ROOM = { width: 400, height: 600 };

export function box(el: Element, left: number, top: number, width: number, height: number): void {
  (el as HTMLElement).getBoundingClientRect = () =>
    ({ left, top, width, height, right: left + width, bottom: top + height, x: left, y: top, toJSON() {} }) as DOMRect;
}

/** Sets up a page whose pictures load without a network. */
export function installPictures(): void {
  installIO(true);
  sizes.clear();
  setLazyLoaders({ chart: never, diagram: never, media: () => Promise.resolve({ openMedia }) });
  (window as unknown as { Image: unknown }).Image = FakeImage;
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
    const on = this.classList.contains("cz-over-stage") ? ROOM : { width: 0, height: 0 };
    return { left: 0, top: 0, x: 0, y: 0, ...on, right: on.width, bottom: on.height, toJSON() {} } as DOMRect;
  });
  vi.spyOn(HTMLMediaElement.prototype, "play").mockResolvedValue(undefined);
  vi.spyOn(HTMLMediaElement.prototype, "pause").mockReturnValue(undefined);
}

export const file = (name: string, type = "image/png", more: Partial<FileRef> = {}): FileRef => ({
  sha256: name,
  name,
  type,
  size: 8_000_000,
  ...more,
});

export const gallery = (n: number): AttachmentView => ({
  index: 0,
  data: {
    template: "t",
    slots: [
      {
        name: "shots",
        block: "gallery",
        label: "Before and after",
        value: Array.from({ length: n }, (_, i) => ({ file: file(`g${i + 1}.png`), caption: `Shot ${i + 1}` })),
      },
    ],
  },
});

/** Draws a post on the page with a host that opens its pictures. */
export async function draw(atts: AttachmentView[], media: MediaHost = {}, over: Partial<ViewerOptions> = {}) {
  const el = document.createElement("div");
  document.body.replaceChildren(el);
  const opts = options({ media, ...over });
  const post: PostViewer = renderPost(el, atts, opts);
  await flush();
  await flush();
  return { post, opts, el };
}

export const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]');
export const shown = (): HTMLElement => {
  const d = dialog();
  if (!d) throw new Error("nothing is open");
  return d;
};
export const named = (name: string | RegExp): HTMLButtonElement => {
  const all = [...document.querySelectorAll<HTMLButtonElement>(".cz-over button")].filter((b) => !b.closest("[hidden]"));
  const hit = all.find((b) => {
    const own = b.getAttribute("aria-label") ?? b.textContent ?? "";
    return typeof name === "string" ? own === name : name.test(own);
  });
  if (!hit) throw new Error(`no button ${String(name)} among ${all.map((b) => b.getAttribute("aria-label") ?? b.textContent).join(", ")}`);
  return hit;
};
export const has = (name: string): boolean => {
  try {
    return !!named(name);
  } catch {
    return false;
  }
};

export async function press(what: HTMLElement): Promise<void> {
  what.click();
  await flush();
}

export async function key(name: string, more: KeyboardEventInit = {}): Promise<KeyboardEvent> {
  const e = new KeyboardEvent("keydown", { key: name, bubbles: true, cancelable: true, ...more });
  (document.activeElement ?? document.body).dispatchEvent(e);
  await flush();
  return e;
}

/** Opens the nth picture or video of the page. */
export async function open(nth = 0): Promise<HTMLElement> {
  const all = document.querySelectorAll<HTMLElement>("[data-opens]");
  await press(all[nth] as HTMLElement);
  await flush();
  return all[nth] as HTMLElement;
}

export interface Touch {
  id?: number;
  type?: string;
  /** When, in milliseconds. */
  t?: number;
}

export function pointer(what: string, on: Element, x: number, y: number, { id = 1, type = "touch", t = 0 }: Touch = {}): void {
  const e = new PointerEvent(what, { bubbles: true, cancelable: true, clientX: x, clientY: y, pointerId: id, pointerType: type });
  Object.defineProperty(e, "timeStamp", { value: t });
  on.dispatchEvent(e);
}

/** One finger from one place to another in ms, with as many moves between as asked. */
export function swipe(on: Element, from: [number, number], to: [number, number], ms: number, moves = 4, type = "touch"): void {
  pointer("pointerdown", on, ...from, { type });
  for (let i = 1; i <= moves; i++) {
    const at = i / (moves + 1);
    pointer("pointermove", on, from[0] + (to[0] - from[0]) * at, from[1] + (to[1] - from[1]) * at, { t: ms * at, type });
  }
  pointer("pointerup", on, ...to, { t: ms, type });
}
export const stage = () => document.querySelector<HTMLElement>(".cz-over-stage") as HTMLElement;
export const plate = () => document.querySelector<HTMLElement>(".cz-over-plate") as HTMLElement;
