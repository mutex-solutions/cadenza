/** The row of signs above an opened picture, and the "…" menu that has the rest in words. */
import { PICTURES } from "@cadenza/strings";
import { h } from "../dom.ts";
import { icon } from "./media-icons.ts";

export type Act = "download" | "send" | "comment" | "copy" | "background";

interface Shown {
  name: string;
  shown: boolean;
  disabled?: boolean;
  /** For one that is on or off. */
  on?: boolean;
}

/** As they stand in the row. The first go into the menu first when it is too narrow. */
const ROW: Act[] = ["download", "send", "copy", "comment"];
const MENU: Act[] = [...ROW, "background"];

export class ActionBar {
  readonly el: HTMLElement;
  private readonly doc: Document;
  private readonly more: HTMLButtonElement;
  readonly details: HTMLElement;
  private readonly choices: HTMLElement;
  private readonly menu: HTMLElement;
  private readonly buttons = new Map<Act, HTMLButtonElement>();
  private readonly items = new Map<Act, HTMLButtonElement>();
  private shown = new Set<Act>();

  constructor(doc: Document, run: Record<Act, () => void>) {
    this.doc = doc;
    this.more = this.sign("more", () => this.toggle());
    this.more.setAttribute("aria-expanded", "false");
    name(this.more, PICTURES.more);
    for (const act of ROW) this.buttons.set(act, this.sign(act, run[act]));
    for (const act of MENU) {
      const role = act === "background" ? "menuitemcheckbox" : "menuitem";
      const item = h(doc, "button", { attrs: { type: "button", role, tabindex: "-1" } }, icon(doc, act), h(doc, "span"));
      item.addEventListener("click", () => {
        this.close(true);
        run[act]();
      });
      this.items.set(act, item);
    }
    this.choices = h(doc, "div", { attrs: { role: "menu", "aria-label": PICTURES.more } }, ...this.items.values());
    this.details = h(doc, "div", { class: "cz-over-details", attrs: { tabindex: "-1" } });
    this.menu = h(doc, "div", { class: "cz-over-menu" }, this.choices, this.details);
    this.menu.hidden = true;
    this.el = h(doc, "div", { class: "cz-over-acts" }, ...this.buttons.values(), this.more, this.menu);
  }

  /** A button that shows its name below it on hover, until it is pressed: what the press did is said there. */
  private sign(what: Act | "more", press: () => void): HTMLButtonElement {
    const hint = h(this.doc, "span", { class: "cz-over-hint", attrs: { "aria-hidden": "true" } });
    const b = h(this.doc, "button", { attrs: { type: "button" } }, icon(this.doc, what), hint);
    b.addEventListener("click", () => {
      b.classList.add("cz-used");
      press();
    });
    b.addEventListener("pointerleave", () => b.classList.remove("cz-used"));
    return b;
  }

  get open(): boolean {
    return !this.menu.hidden;
  }

  set(act: Act, to: Shown): void {
    if (to.shown) this.shown.add(act);
    else this.shown.delete(act);
    const [button, item] = [this.buttons.get(act), this.items.get(act)];
    for (const b of [button, item]) {
      if (!b) continue;
      name(b, to.name);
      b.disabled = !!to.disabled;
    }
    if (to.on === undefined) return;
    button?.setAttribute("aria-pressed", String(to.on));
    if (act === "background") item?.setAttribute("aria-checked", String(to.on));
  }

  /** Shares the actions out between the row and the menu, by the room there is. */
  fit(): void {
    const { activeElement } = this.doc;
    const row = ROW.filter((act) => this.shown.has(act));
    const wide = this.more.offsetWidth;
    const room = wide ? Math.max(1, Math.floor(this.el.clientWidth / wide)) : Infinity;
    const left = row.slice(0, Math.max(0, row.length + 1 - room));
    for (const [act, b] of this.buttons) b.hidden = !row.includes(act) || left.includes(act);
    for (const [act, item] of this.items) item.hidden = !this.shown.has(act) || (row.includes(act) && !left.includes(act));
    this.choices.hidden = !left.length && !this.shown.has("background");
    if (activeElement instanceof HTMLElement && activeElement.hidden && this.el.contains(activeElement)) this.more.focus();
  }

  /** The button for a comment, or the menu that has it. */
  focusComment(): void {
    const b = this.buttons.get("comment");
    (b?.hidden ? this.more : b)?.focus({ preventScroll: true });
  }

  private toggle(): void {
    if (this.open) return this.close(true);
    this.menu.hidden = false;
    this.more.setAttribute("aria-expanded", "true");
    this.menu.scrollTop = 0;
    (this.stops()[0] ?? this.details).focus({ preventScroll: true });
  }

  close(focus: boolean): void {
    if (!this.open) return;
    if (focus) this.more.focus({ preventScroll: true });
    this.menu.hidden = true;
    this.more.setAttribute("aria-expanded", "false");
  }

  private stops(): HTMLButtonElement[] {
    return [...this.items.values()].filter((b) => !b.hidden && !b.disabled);
  }

  /** Has every key while the menu is open; says whether it used this one. */
  key(key: string): boolean {
    if (key === "Escape" || key === "Tab") {
      this.close(true);
      return true;
    }
    const stops: HTMLElement[] = this.stops();
    if (this.doc.activeElement === this.details) {
      if (key !== "ArrowUp" || this.menu.scrollTop > 0 || !stops.length) return false;
      stops.at(-1)?.focus();
      return true;
    }
    if (this.menu.scrollHeight > this.menu.clientHeight) stops.push(this.details);
    const at = stops.indexOf(this.doc.activeElement as HTMLButtonElement);
    const to = { ArrowDown: at + 1, ArrowUp: at < 0 ? -1 : at - 1, Home: 0, End: -1 }[key];
    if (to === undefined) return false;
    stops[(to + stops.length) % stops.length]?.focus();
    return true;
  }

  /** Whether a press there leaves the menu. */
  isOutside(target: Node): boolean {
    return this.open && !this.menu.contains(target) && !this.more.contains(target);
  }
}

function name(b: HTMLButtonElement, text: string): void {
  const words = b.querySelector("span");
  if (!words || words.textContent === text) return;
  words.textContent = text;
  if (!b.role?.startsWith("menuitem")) b.setAttribute("aria-label", text);
}
