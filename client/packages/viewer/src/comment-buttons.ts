// The comment button of each part of a post: at the end of a block's title line, on a file's or web page's own line, and
// at each heading of a text. It lies beside the line and takes no room in it, so nothing moves when a number appears.
import { commentButtonName, headingLabels, postParts, samePart, type CommentPlace } from "@cadenza/app-state";
import { h } from "./dom.ts";
import type { AttachmentView, CommentsHost, Marker, Spot } from "./types.ts";

const MARK = "M5 5h14a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1h-7l-4 4v-4H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1z";

function mark(doc: Document): Element {
  const ns = "http://www.w3.org/2000/svg";
  const svg = doc.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  const path = doc.createElementNS(ns, "path");
  path.setAttribute("d", MARK);
  svg.append(path);
  return svg;
}

class CommentButton {
  readonly el: HTMLButtonElement;
  private readonly word: HTMLElement;
  private n = 0;
  /** It may still get the hint: it had none so far. */
  private fresh = true;

  constructor(
    doc: Document,
    private readonly place: CommentPlace,
    private readonly host: CommentsHost,
  ) {
    this.word = h(doc, "span");
    this.el = h(doc, "button", { class: "cz-comment", attrs: { type: "button" } }, mark(doc), this.word);
    this.el.addEventListener("click", (e) => {
      e.stopPropagation();
      // The hint is over once any of the buttons was pressed. Its room stays, so that a long title doesn't break anew.
      for (const b of Array.from(doc.querySelectorAll(".cz-comment-say"))) {
        b.classList.remove("cz-comment-say");
        const n = b.classList.contains("cz-commented") && b.lastElementChild?.textContent?.replace(/\D/g, "");
        b.lastElementChild?.replaceChildren(n || "");
      }
      this.show(this.n);
      // Safari doesn't focus a button that is clicked, and closing the comments returns to it.
      this.el.focus({ preventScroll: true });
      host.open(place);
    });
    this.show(0);
  }

  show(n: number): void {
    this.n = n;
    // Phone apps pass a boolean to viewer.js. The web app asks again as permissions change.
    const { readOnly: mode } = this.host;
    const readOnly = typeof mode === "function" ? mode() : !!mode;
    // Somebody who may comment only now, as when it wasn't known yet whose this is, gets the hint then.
    if (this.fresh && !readOnly) {
      this.fresh = false;
      if (this.host.hint?.()) this.el.classList.add("cz-comment-say", "cz-comment-wide");
    }
    this.el.setAttribute("aria-label", commentButtonName(this.place.label, n));
    this.el.classList.toggle("cz-commented", n > 0);
    // The first button also says what it is when it has comments: the hint shows only once.
    const say = this.el.classList.contains("cz-comment-say");
    const hint = n ? `${n} ${n === 1 ? "comment" : "comments"}` : "Comment";
    this.word.textContent = say ? hint : `${n || ""}`;
    // Someone who can only read has nothing to open where nobody commented.
    this.el.hidden = readOnly && !n;
  }
}

/** Puts the button of a file or web page without a title of its own on the line it has, else on one under it. */
function onFile(doc: Document, section: HTMLElement, button: HTMLElement): void {
  const line = section.querySelector(".cz-file, .cz-page-line, .cz-video-bar");
  // Before the place where a file says that it couldn't be opened.
  if (line) line.insertBefore(button, line.querySelector(":scope > .cz-file-status:last-child"));
  else section.append(h(doc, "div", { class: "cz-comment-line" }, button));
}

/** The text of a post that is nothing but one, as when an agent sends a Markdown file. */
function onlyText(sections: readonly HTMLElement[]): HTMLElement | null | undefined {
  const slots = sections.length === 1 ? sections[0]?.querySelectorAll<HTMLElement>(":scope > .cz-slot") : undefined;
  return slots?.length === 1 && slots[0]?.dataset.block === "text" ? slots[0].querySelector<HTMLElement>(":scope > .cz-md") : undefined;
}

/** The buttons of a post's parts. */
export class CommentButtons {
  /** Those at the headings of a post that is only a text; a comment there names the heading, as in a canvas. */
  readonly headings: HeadingButtons | undefined;
  private readonly buttons: { spot: Spot; button: CommentButton }[] = [];

  constructor(doc: Document, sections: readonly HTMLElement[], attachments: readonly AttachmentView[], host: CommentsHost) {
    const indexed = attachments.map((a, i) => ({ ...a, index: a.index ?? i }));
    for (const { label, spot } of postParts({ attachments: indexed })) {
      const section = sections.find((s) => Number(s.dataset.index) === spot.attachment);
      const slot = section && spot.block !== undefined && [...section.children].find((s) => (s as HTMLElement).dataset.slot === spot.block);
      if (!section || (spot.block !== undefined && !slot)) continue;
      const button = new CommentButton(doc, { label, spot }, this.buttons.length ? { ...host, hint: undefined } : host);
      this.buttons.push({ spot, button });
      if (slot) slot.querySelector(":scope > h3")?.after(button.el);
      else onFile(doc, section, button.el);
    }
    const text = onlyText(sections);
    // The part's own button comes before them and has the hint.
    if (text) this.headings = commentHeadings(text, { ...host, hint: undefined });
  }

  /** Whether a part has a button, whose number then stands for the comments on the part as a whole. */
  has(spot: Spot): boolean {
    return this.buttons.some((b) => samePart(b.spot, spot));
  }

  count(markers: readonly Marker[]): void {
    for (const b of this.buttons) b.button.show(markers.filter((m) => samePart(m.spot, b.spot)).length);
  }
}

/** The buttons of a post's parts, where somebody can comment on it. */
export function commentButtons(
  doc: Document,
  sections: readonly HTMLElement[],
  attachments: readonly AttachmentView[],
  host: CommentsHost | undefined,
): CommentButtons | undefined {
  return host && new CommentButtons(doc, sections, attachments, host);
}

/** The buttons at the headings of a text. */
export interface HeadingButtons {
  /** What the headings are called, one for each button. */
  labels: readonly string[];
  /** Shows how many comments each heading has, by its label. */
  show(counts: Readonly<Record<string, number>>): void;
  remove(): void;
}

/**
 * Gives each heading of a text its button. whole: a text without any heading gets one for all of it, on a line after it,
 * because nothing else in the post could be commented on.
 */
export function commentHeadings(text: HTMLElement, host: CommentsHost, whole = false): HeadingButtons {
  const doc = text.ownerDocument;
  const headings = Array.from(text.querySelectorAll<HTMLElement>("h1,h2,h3,h4,h5,h6")).filter(
    (el) => !el.closest("blockquote,li,td") && el.textContent?.trim(),
  );
  const labels = headingLabels(
    headings.map((el) => el.textContent ?? ""),
    host.taken,
  );
  const made: { label: string; button: CommentButton; undo: () => void }[] = [];
  const add = (label: string, put: (button: HTMLElement) => () => void) => {
    const button = new CommentButton(doc, { label }, made.length ? { ...host, hint: undefined } : host);
    made.push({ label, button, undo: put(button.el) });
  };
  headings.forEach((el, i) =>
    add(labels[i] ?? "", (button) => {
      // A screen reader hears the heading without the button's name.
      el.setAttribute("aria-label", el.textContent?.replace(/\s+/g, " ").trim() ?? "");
      el.classList.add("cz-commentable");
      el.append(button);
      return () => {
        button.remove();
        el.classList.remove("cz-commentable");
        el.removeAttribute("aria-label");
      };
    }),
  );
  if (!made.length && whole)
    add("", (button) => {
      const line = h(doc, "div", { class: "cz-comment-line" }, button);
      text.append(line);
      return () => line.remove();
    });
  return {
    labels: made.map((m) => m.label),
    show: (counts) => {
      for (const { label, button } of made) button.show(Object.hasOwn(counts, label) ? (counts[label] ?? 0) : 0);
    },
    remove: () => {
      for (const { undo } of made) undo();
    },
  };
}

/** The size of the reader's text, 1px at the usual one. */
const U = "var(--_u,var(--cz-u,max(1px,.0625rem)))";
/** How much the buttons grow with it: half as large again at most, so that a title beside one keeps its room. */
const K = `min(${U},1.5px)`;

/**
 * The buttons' styles. A text's headings are outside the viewer's root, so the colors fall back on what the host sets.
 * The touch area is 44 px. At the end of a line it reaches to the left only, because the track of a post cuts off what is
 * outside it; for the same reason the track gets room above and below for the buttons there, and nothing moves. That room
 * is not in the height a track of several parts is given (strip.ts).
 */
export const COMMENT_CSS = `
.cz-comment{--_l:var(--_line,var(--cz-line,#dfe3e8));--_a:var(--_accent,var(--cz-accent,#0b6bcb));position:relative;flex:none;box-sizing:border-box;display:inline-flex;align-items:center;justify-content:center;gap:calc(4*${K});min-width:calc(28*${K});height:calc(28*${K});padding:0 5px;margin:0;border:1px solid color-mix(in srgb,var(--_muted,var(--cz-muted,#5d6875)) 45%,var(--_l));border-radius:8px;background:none;color:var(--_muted,var(--cz-muted,#5d6875));font:inherit;letter-spacing:0;white-space:nowrap;cursor:pointer;user-select:none;-webkit-user-select:none;-webkit-tap-highlight-color:transparent}
.cz-comment[hidden]{display:none}
.cz-comment::after{content:"";position:absolute;inset:min(-1px,calc(14*${K} - 23px))}
.cz-slot>.cz-comment::after,.cz-page>.cz-comment::after,.cz-commentable>.cz-comment::after,.cz-comment-line>.cz-comment::after,.cz-page-line>.cz-comment::after{right:-1px;left:min(-1px,calc(28*${K} - 45px))}
.cz-page-line>.cz-comment{margin-left:9px}
.cz-track:has(.cz-comment){box-sizing:content-box;padding:10px 0;margin:-10px 0}
.cz-file>.cz-comment{margin-left:auto}
.cz-nav{position:relative;z-index:1}
.cz-comment svg{flex:none;width:calc(15*${K});height:calc(15*${K});fill:none;stroke:currentColor;stroke-width:2;stroke-linejoin:round}
.cz-comment span{font:700 calc(12*${K})/1 var(--_mono,var(--cz-mono,ui-monospace,monospace))}
.cz-comment span:empty{display:none}
.cz-comment.cz-commented,.cz-comment.cz-comment-say{color:var(--_a);padding:0 7px}
.cz-comment.cz-commented{border-color:transparent;background:color-mix(in srgb,var(--_a) 12%,var(--_bg,var(--cz-bg,#fff)))}
.cz-comment.cz-comment-say{border-color:var(--_a)}
.cz-comment-say span{font:600 min(calc(13*${K}),3.6vw)/1 system-ui,sans-serif}
.cz-comment:focus-visible{outline:2px solid var(--_a);outline-offset:-2px}
@media (hover:hover){.cz-comment:hover{border-color:var(--_a);color:var(--_a)}}
.cz-slot>.cz-comment,.cz-page>.cz-comment,.cz-commentable>.cz-comment{position:absolute;z-index:1;right:0}
.cz-slot>.cz-comment{top:calc(11.25*${U} - 14*${K})}
.cz-page>.cz-comment{top:calc(.84em + 4px - 14*${K})}
.cz-slot:has(>.cz-comment)>h3,.cz-page:has(>.cz-comment)>.cz-page-title,.cz-commentable{padding-right:calc(52*${K})}
.cz-slot:has(>.cz-comment-wide)>h3,.cz-page:has(>.cz-comment-wide)>.cz-page-title,.cz-commentable:has(>.cz-comment-wide){padding-right:min(calc(128*${K}),36vw)}
.cz-commentable{position:relative}
.cz-commentable>.cz-comment{top:0;top:calc(.5lh - 14*${K})}
.cz-slot:has(>.cz-comment)>.cz-md:has(>.cz-commentable:first-child){padding-top:8px}
.cz-comment-line{display:flex;justify-content:flex-end;margin-top:8px}
.cz-page-line[hidden]:has(>.cz-comment:not([hidden])){display:flex}
.cz-page-line[hidden]>:not(.cz-comment){display:none}
.cz-fullscreen .cz-comment{display:none}
.cz-picking .cz-comment{visibility:hidden}
`;
