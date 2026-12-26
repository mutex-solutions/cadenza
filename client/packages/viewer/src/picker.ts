// Pointing at a spot of a post: a bar says what to do, the next press on the post gives the spot, and Escape or Cancel
// gives none.
import { h } from "./dom.ts";
import { spotFor } from "./spots.ts";
import type { Spot } from "./types.ts";

export class SpotPicker {
  /** What shows meanwhile: what to do, and Cancel. */
  readonly bar: HTMLElement;
  private pending: ((s: Spot | null) => void) | null = null;
  private start: { x: number; y: number; target: Element } | null = null;
  // The click that follows the pointerup that finished a pick must not act: open the image, or close what the host has
  // shown for the spot meanwhile, which on a touch screen lies under the finger by then.
  private swallowClick = false;
  private readonly off = new AbortController();

  constructor(
    private readonly doc: Document,
    private readonly root: HTMLElement,
  ) {
    const cancel = h(doc, "button", { text: "Cancel", attrs: { type: "button" } });
    cancel.addEventListener("click", () => this.finish(null));
    const say = h(doc, "span", { text: "Tap the spot you want to comment on · Esc to cancel" });
    this.bar = h(doc, "div", { class: "cz-pickbar", attrs: { role: "status" } }, say, cancel);
    const listen = <K extends keyof DocumentEventMap>(on: Document | HTMLElement, type: K, act: (e: DocumentEventMap[K]) => void) =>
      on.addEventListener(type, act as EventListener, { capture: true, signal: this.off.signal });
    listen(doc, "pointerdown", () => (this.swallowClick = false));
    listen(root, "pointerdown", (e) => this.down(e));
    listen(root, "pointerup", (e) => this.up(e));
    listen(doc, "click", (e) => this.click(e));
    listen(doc, "keydown", (e) => this.key(e));
  }

  /** The spot pressed next, or null when that was cancelled. */
  pick(): Promise<Spot | null> {
    this.cancel();
    this.root.classList.add("cz-picking");
    return new Promise((resolve) => (this.pending = resolve));
  }

  cancel(): void {
    if (this.pending) this.finish(null);
  }

  stop(): void {
    this.cancel();
    this.off.abort();
  }

  private finish(s: Spot | null): void {
    const done = this.pending;
    this.pending = null;
    this.start = null;
    this.root.classList.remove("cz-picking");
    done?.(s);
  }

  private down(e: MouseEvent): void {
    if (!this.pending || this.bar.contains(e.target as Node)) return;
    this.start = { x: e.clientX ?? 0, y: e.clientY ?? 0, target: e.target as Element };
    e.preventDefault();
  }

  private up(e: MouseEvent): void {
    const { start } = this;
    if (!this.pending || !start || this.bar.contains(e.target as Node)) return;
    e.preventDefault();
    e.stopPropagation();
    const spot = spotFor(this.doc, start.target, e.clientX ?? 0, e.clientY ?? 0, start);
    this.start = null;
    if (!spot) return;
    this.swallowClick = true;
    this.finish(spot);
  }

  private click(e: MouseEvent): void {
    const on = e.target as Node;
    const inside = this.root.contains(on);
    // A screen reader or a key presses without a pointer (detail 0): that is never the click of the tap.
    const ofTheTap = this.swallowClick && (inside || e.detail > 0);
    this.swallowClick = false;
    if (!ofTheTap && !(this.pending && inside && !this.bar.contains(on))) return;
    e.preventDefault();
    e.stopPropagation();
  }

  private key(e: KeyboardEvent): void {
    this.swallowClick = false;
    if (!this.pending || e.key !== "Escape") return;
    // The host's own Escape would leave the page, or close what it shows now.
    e.preventDefault();
    e.stopPropagation();
    this.finish(null);
  }
}
