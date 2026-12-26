/**
 * A paged post on screen: one page at a time, Contents with Find, links between pages, folded parts and Back to the
 * exact place. Every page stays in the document, hidden, so what a reader left on one is still there on return.
 */
import { pagesOf, parsePlace, placeTarget, type PageEntry, type PagePlace } from "@cadenza/app-state";
import { h, INNER_LINK } from "../dom.ts";
import type { PageButton, PagedView, PagesArgs, PagesHost, Scroller } from "../types.ts";
import { buildChrome, drawContents, GO, injectPagesStyles, type Chrome } from "./pages-dom.ts";
import { findInPages, indexPages } from "./pages-find.ts";

/** Where the reader was before a step, to return to. */
interface Return {
  contents: boolean;
  page: string;
  query: string;
  /** The folded parts that were open. */
  open: string[];
  /** The part at the top of the screen and how far below the top it was. */
  anchor: HTMLElement;
  offset: number;
  focus: HTMLElement | null;
  /** The place a link in Contents led to: the list is drawn anew, so its link is found again by this. */
  link: string | null;
}

/** The room between the bar and the part a link opens. */
const GAP = 12;

const MISSING = "That page isn't in this version.";

/** The box of questions about a part, when the app made it before the pages were here: it goes where its part goes. */
function after(slot: HTMLElement): HTMLElement[] {
  const box = slot.nextElementSibling;
  return box instanceof HTMLElement && box.classList.contains("cz-place") && box.dataset.slot === slot.dataset.slot ? [box] : [];
}

function windowScroller(doc: Document): Scroller {
  return { top: () => 0, by: (dy) => doc.defaultView?.scrollBy?.({ top: dy, behavior: "instant" }) };
}

const top = (el: Element) => el.getBoundingClientRect().top;

class Pages implements PagedView {
  private readonly doc: Document;
  private readonly section: HTMLElement;
  private readonly host: PagesHost;
  private readonly pages: PageEntry[];
  private readonly els = new Map<string, HTMLElement>();
  private readonly slots = new Map<string, HTMLElement>();
  private readonly folds = new Map<string, HTMLButtonElement>();
  private readonly ui: Chrome;
  private readonly scroller: Scroller;
  private readonly trail: Return[] = [];
  private page: string;
  private contents = false;
  private readonly unwatch: (() => void) | undefined;

  constructor(a: PagesArgs) {
    this.doc = a.doc;
    this.section = a.section;
    this.host = a.host;
    this.pages = pagesOf(a.view);
    this.page = this.pages[0]?.id ?? "";
    this.scroller = a.host.scroller ?? windowScroller(a.doc);
    this.ui = buildChrome(a.doc);
    injectPagesStyles(a.doc);
    this.section.classList.add("cz-paged");
    this.section.closest(".cz-post")?.classList.add("cz-has-pages");
    for (const el of Array.from(this.section.querySelectorAll<HTMLElement>(":scope > .cz-slot"))) this.slots.set(el.dataset.slot ?? "", el);
    for (const s of a.view.slots) this.heading(s.name, s.heading, s.folded === true);
    this.layOut();
    this.links();
    this.listen();
    this.start(a.host.at);
    this.unwatch = this.host.onHead?.(() => this.stick());
  }

  /** A part's own heading in place of the label older viewers show; a folded part's heading opens and closes it. */
  private heading(name: string, heading: string | undefined, folded: boolean): void {
    const el = this.slots.get(name);
    const h3 = el?.querySelector<HTMLElement>(":scope > h3");
    if (!el || !h3) return;
    if (!heading) {
      el.prepend(...Array.from(h3.querySelectorAll(".cz-marker")));
      h3.remove();
      // Its choices come right under the page's title.
      for (const h4 of el.querySelectorAll(".cz-choice > h4")) h4.setAttribute("aria-level", "3");
      return;
    }
    h3.firstChild?.remove();
    if (!folded) {
      h3.prepend(heading);
      return;
    }
    const b = h(this.doc, "button", { class: "cz-fold", text: heading, attrs: { type: "button" } });
    b.addEventListener("click", () => this.fold(name, b.getAttribute("aria-expanded") !== "true"));
    h3.prepend(b);
    this.folds.set(name, b);
    this.fold(name, false);
  }

  private fold(name: string, open: boolean): void {
    this.folds.get(name)?.setAttribute("aria-expanded", String(open));
    if (this.folds.has(name)) this.slots.get(name)?.classList.toggle("cz-folded", !open);
  }

  /** Puts each part on its page. A part the map leaves out goes on the first page, so nothing is lost. */
  private layOut(): void {
    const placed = new Set<string>();
    for (const p of this.pages) {
      const title = h(this.doc, "h2", { class: "cz-page-title", text: p.title, attrs: { tabindex: "-1" } });
      const el = h(this.doc, "div", { class: "cz-page", attrs: { "data-page": p.id } }, title);
      // A host can place questions before the pages module has loaded.
      const question = this.slots.get(p.parts[0] ?? "")?.previousElementSibling;
      if (question?.getAttribute("data-for-page") === p.id) el.append(question);
      for (const name of p.parts) {
        const slot = this.slots.get(name);
        if (!slot || placed.has(name)) continue;
        placed.add(name);
        el.append(slot, ...after(slot));
      }
      this.els.set(p.id, el);
    }
    const first = this.els.get(this.page);
    for (const [name, slot] of this.slots) if (!placed.has(name)) first?.append(slot, ...after(slot));
    this.commentButtons();
    const { bar, note, panel, foot } = this.ui;
    const whole = this.section.querySelectorAll(":scope > .cz-place");
    this.section.append(bar, note, panel, ...this.els.values(), foot, ...whole);
  }

  /** The comment button of a part without a heading goes to its page's title, or on a line of its own. */
  private commentButtons(): void {
    for (const el of this.els.values())
      for (const slot of Array.from(el.querySelectorAll(":scope > .cz-slot"))) {
        const button = slot.querySelector(":scope > .cz-comment");
        if (!button || slot.querySelector(":scope > h3")) continue;
        if (!el.querySelector(":scope > .cz-comment")) el.firstElementChild?.after(button);
        else {
          const line = h(this.doc, "div", { class: "cz-comment-line" });
          button.replaceWith(line);
          line.append(button);
        }
      }
  }

  private href(place: PagePlace): string {
    return this.host.href?.(place) ?? `#${placeTarget(place)}`;
  }

  /** The place a link names, when this post has it. A part that is not on the page leaves the page. */
  private resolve(place: PagePlace | undefined): PagePlace | undefined {
    const page = this.pages.find((p) => p.id === place?.page);
    if (!page) return undefined;
    return place?.part && page.parts.includes(place.part) ? { page: page.id, part: place.part } : { page: page.id };
  }

  /** Links in the text to a page or part of this post open it; one that names nothing stays plain words. */
  private links(): void {
    for (const a of Array.from(this.section.querySelectorAll<HTMLAnchorElement>(`a[${INNER_LINK}]`))) {
      const place = parsePlace(a.getAttribute(INNER_LINK));
      const there = this.resolve(place);
      if (!place || !there || there.part !== place.part) continue;
      a.setAttribute(GO, placeTarget(place));
      a.setAttribute("href", this.href(place));
      a.classList.add("cz-inner");
    }
  }

  private readonly onClick = (e: MouseEvent) => {
    const a = (e.target as Element | null)?.closest?.<HTMLElement>(`a[${GO}]`);
    if (!a || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const place = parsePlace(a.getAttribute(GO));
    if (!place) return;
    e.preventDefault();
    // Safari doesn't focus a link that is clicked, and Back returns to it.
    a.focus({ preventScroll: true });
    this.open(place);
  };

  private readonly onKey = (e: KeyboardEvent) => {
    if (e.key !== "Escape" || !this.contents) return;
    e.stopPropagation();
    this.stepBack();
  };

  private listen(): void {
    const ui = this.ui;
    this.section.addEventListener("click", this.onClick);
    this.section.addEventListener("keydown", this.onKey);
    ui.back.addEventListener("click", () => this.stepBack());
    ui.contents.addEventListener("click", () => this.press("contents"));
    ui.query.addEventListener("input", () => this.list());
    for (const [b, d] of [
      [ui.prev, -1],
      [ui.next, 1],
      [ui.footPrev, -1],
      [ui.footNext, 1],
    ] as const)
      b.addEventListener("click", () => this.step(d));
  }

  private start(at: PagePlace | undefined): void {
    const place = this.resolve(at);
    if (at && !place) this.say(this.host.missing ?? MISSING);
    if (place) {
      this.page = place.page;
      if (place.part) this.fold(place.part, true);
    }
    this.draw();
    if (place?.part) this.arrive(place.part, false);
    if (at || this.host.ownBar) this.tell("replace", place?.part);
  }

  private say(note: string): void {
    this.ui.note.textContent = note;
    this.ui.note.hidden = false;
  }

  missing(): void {
    this.say(this.host.missing ?? MISSING);
    this.tell("replace");
  }

  private at(): number {
    return this.pages.findIndex((p) => p.id === this.page);
  }

  private draw(): void {
    const ui = this.ui;
    const i = this.at();
    const n = this.pages.length;
    for (const [id, el] of this.els) el.hidden = this.contents || id !== this.page;
    ui.panel.hidden = !this.contents;
    ui.bar.hidden = this.host.ownBar === true;
    // One page has nowhere to step to; Contents is still there, for Find.
    for (const el of [ui.pos, ui.prev, ui.next]) el.hidden = n < 2;
    ui.foot.hidden = this.contents || n < 2;
    ui.back.hidden = this.trail.length === 0;
    ui.contents.setAttribute("aria-expanded", String(this.contents));
    ui.pos.textContent = `${i + 1} of ${n}`;
    ui.prev.disabled = this.contents || i <= 0;
    ui.next.disabled = this.contents || i >= n - 1;
    ui.footPrev.hidden = i <= 0;
    ui.footNext.hidden = i >= n - 1;
    ui.footPrev.textContent = `‹ ${this.pages[i - 1]?.title ?? ""}`;
    ui.footNext.textContent = `${this.pages[i + 1]?.title ?? ""} ›`;
    this.stick();
  }

  /** Puts this post's bar under the host's own bars. */
  private stick(): void {
    this.section.style.setProperty("--cz-head", `${this.host.head?.() ?? 0}px`);
  }

  private counts: Record<string, number> = {};

  countQuestions(counts: Record<string, number>): void {
    this.counts = counts;
    if (this.contents) this.badges();
  }

  private badges(): void {
    for (const link of this.ui.list.querySelectorAll<HTMLElement>(".cz-contents-page")) {
      const id = link.getAttribute(GO) ?? "";
      const n = Object.hasOwn(this.counts, id) ? this.counts[id] : 0;
      link.querySelector(".cz-page-left")?.remove();
      if (n)
        link.append(
          h(this.doc, "span", {
            class: "cz-page-left",
            text: String(n),
            attrs: { lang: "en", "aria-label": `${n} open question${n === 1 ? "" : "s"}` },
          }),
        );
    }
  }

  private list(): void {
    const index = indexPages(this.pages, (name) => this.slots.get(name));
    drawContents(this.ui, findInPages(index, this.ui.query.value), this.page, (p) => this.href(p));
    this.badges();
  }

  /** The line a part sits on after a jump: under the host's bars and, where it sticks, this post's own bar. */
  private edge(): number {
    return this.scroller.top() + (this.host.head?.() ?? 0);
  }

  private here(): Return {
    const edge = this.edge();
    const parts = this.contents ? [] : (this.pages[this.at()]?.parts ?? []).flatMap((n) => this.slots.get(n) ?? []);
    const anchor = parts.find((el) => el.getBoundingClientRect().bottom > edge) ?? this.section;
    const active = this.doc.activeElement;
    return {
      contents: this.contents,
      page: this.page,
      query: this.ui.query.value,
      open: [...this.folds].filter(([, b]) => b.getAttribute("aria-expanded") === "true").map(([name]) => name),
      anchor,
      offset: top(anchor) - edge,
      focus: active instanceof HTMLElement && active !== this.doc.body ? active : null,
      link: this.contents ? (active?.getAttribute(GO) ?? null) : null,
    };
  }

  /** Brings what was opened to the top: a part under the bar, a page from its start when the reader was further down. */
  private arrive(part: string | undefined, focus: boolean): void {
    const slot = part ? this.slots.get(part) : undefined;
    if (slot) {
      const bar = this.host.scroller || this.ui.bar.hidden ? 0 : this.ui.bar.getBoundingClientRect().height;
      this.scroller.by(top(slot) - this.edge() - bar - GAP);
    } else {
      const dy = top(this.section) - this.edge();
      if (dy < 0) this.scroller.by(dy);
    }
    if (!focus) return;
    const to = slot ?? (this.contents ? this.ui.panelTitle : this.els.get(this.page)?.querySelector<HTMLElement>(".cz-page-title"));
    if (slot && !slot.hasAttribute("tabindex")) slot.tabIndex = -1;
    to?.focus({ preventScroll: true });
  }

  private tell(how: "push" | "replace" | "back", part?: string): void {
    const i = this.at();
    this.host.onMove?.({
      page: this.page,
      ...(part ? { part } : {}),
      title: this.pages[i]?.title ?? "",
      index: i,
      count: this.pages.length,
      contents: this.contents,
      depth: this.trail.length,
      how,
    });
  }

  open(place: PagePlace, how: "push" | "replace" = "push"): boolean {
    const to = this.resolve(place);
    if (!to) return false;
    if (how === "push") this.trail.push(this.here());
    this.contents = false;
    this.page = to.page;
    // Before anything moves: with a new history entry the browser keeps the old one's scroll place as it is now.
    this.tell(how, to.part);
    this.ui.note.hidden = true;
    if (to.part) this.fold(to.part, true);
    this.draw();
    this.arrive(to.part, true);
    return true;
  }

  press(what: PageButton): void {
    if (what === "contents") {
      if (this.contents) this.stepBack();
      else this.openContents();
    } else if (!this.contents) this.step(what === "next" ? 1 : -1);
  }

  private step(d: number): void {
    const to = this.pages[this.at() + d];
    if (to) this.open({ page: to.id }, "replace");
  }

  private openContents(): void {
    this.trail.push(this.here());
    this.contents = true;
    this.tell("push");
    this.draw();
    this.list();
    this.arrive(undefined, true);
  }

  /** Back as the reader presses it: through the host's history when it keeps one. */
  private stepBack(): void {
    if (this.host.back) this.host.back();
    else this.back();
  }

  back(): boolean {
    const r = this.trail.pop();
    if (!r) return false;
    this.contents = r.contents;
    this.page = r.page;
    // Leaving Contents keeps the words, for Forward.
    if (r.contents) this.ui.query.value = r.query;
    for (const name of this.folds.keys()) this.fold(name, r.open.includes(name));
    this.draw();
    if (r.contents) this.list();
    this.scroller.by(top(r.anchor) - this.edge() - r.offset);
    const link = r.link && [...this.ui.list.querySelectorAll<HTMLElement>(`a[${GO}]`)].find((a) => a.getAttribute(GO) === r.link);
    const focus = link || r.focus;
    if (focus?.isConnected) focus.focus({ preventScroll: true });
    this.tell("back");
    return true;
  }

  destroy(): void {
    this.unwatch?.();
    this.section.removeEventListener("click", this.onClick);
    this.section.removeEventListener("keydown", this.onKey);
  }
}

/** Shows the attachment drawn in `section` as pages. */
export function openPages(a: PagesArgs): PagedView {
  return new Pages(a);
}
