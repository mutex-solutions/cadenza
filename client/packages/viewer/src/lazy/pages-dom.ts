/** What a paged post shows around its pages: the bar, Contents with Find, the links at the foot, and their styles. */
import { placeTarget, type PagePlace } from "@cadenza/app-state";
import { h } from "../dom.ts";
import type { Found } from "./pages-find.ts";

/** Marks a link that opens a page or part, with its target ("plan/checks"). */
export const GO = "data-go";

// A track that scrolls sideways would keep the bar from sticking to the screen, so what comes with the pages sits below
// them.
const CSS = `
.cz-pagebar{position:sticky;top:var(--cz-head,0px);z-index:15;display:flex;flex-wrap:wrap;align-items:center;gap:8px;padding:8px 0;margin:0 0 14px;background:var(--cz-page,var(--_bg));border-bottom:1px solid var(--_line)}
.cz-has-pages .cz-nav{display:none}
.cz-has-pages .cz-track{flex-direction:column;align-items:stretch;overflow:visible}
.cz-has-pages .cz-attachment{flex:none}
.cz-pagebar button,.cz-pagefoot button{font:inherit;font-size:calc(14*var(--_u));min-height:44px;min-width:44px;white-space:nowrap;padding:8px 12px;border:1px solid var(--_line);border-radius:8px;background:var(--_bg);color:var(--_text);cursor:pointer}
.cz-pagebar button:disabled{opacity:.4;cursor:default}
.cz-pagebar button[aria-expanded=true]{background:var(--_text);color:var(--_bg);border-color:var(--_text)}
.cz-pagepos{margin-left:auto;font-size:calc(14*var(--_u));color:var(--_muted);white-space:nowrap}
.cz-page-title{font-size:1.35em;line-height:1.25;font-weight:600;margin:4px 0 18px;outline:0}
.cz-pagefoot{display:flex;justify-content:space-between;gap:8px;margin-top:28px;padding-top:12px;border-top:1px solid var(--_line)}
.cz-pagefoot button{max-width:48%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.cz-pagefoot .cz-foot-next{margin-left:auto}
.cz-contents input{width:100%;font:inherit;min-height:44px;padding:9px 12px;margin:0 0 12px;border:1px solid var(--_line);border-radius:8px;background:var(--_surface);color:var(--_text)}
.cz-contents ul{list-style:none;margin:0;padding:0}
.cz-contents-group{font-size:calc(12*var(--_u));font-weight:600;letter-spacing:.04em;text-transform:uppercase;color:var(--_muted);padding:18px 4px 6px}
.cz-contents a{display:block;padding:12px 4px;border-top:1px solid var(--_line);color:inherit;text-decoration:none;cursor:pointer}
.cz-contents a.cz-contents-page{display:flex;align-items:center}
.cz-page-left{flex:none;margin-inline-start:.65em;padding:0 .55em;border-radius:1em;background:color-mix(in srgb,var(--_accent) 12%,var(--_bg));color:var(--_accent);font-size:.85em;font-weight:600}
.cz-contents a:hover{background:var(--_surface)}
.cz-contents a[aria-current]{font-weight:600}
.cz-contents a.cz-contents-part{padding-left:20px;font-size:.94em}
.cz-contents-part span{display:block;color:var(--_muted)}
.cz-page-note{color:var(--_muted);font-size:calc(14*var(--_u));margin:0 0 12px}
.cz-fold{font:inherit;color:inherit;background:none;border:0;padding:6px 0;min-height:44px;cursor:pointer;display:inline-flex;align-items:center;gap:8px;text-align:left}
.cz-fold::before{content:"▸";content:"▸" / "";color:var(--_muted)}
.cz-fold[aria-expanded=true]::before{content:"▾";content:"▾" / ""}
.cz-folded>:not(h3,.cz-comment){display:none}
.cz-slot:has(>h3>.cz-fold)>.cz-comment{top:8px}
.cz-folded{margin-bottom:8px}
a.cz-inner{color:var(--_accent);text-decoration:none;border-bottom:1px dotted currentColor;cursor:pointer}
a.cz-inner::after{content:" ›";content:" ›" / ""}
.cz-paged .cz-slot>h3::before{display:none}
.cz-paged [hidden]{display:none}
`;

/** Adds the styles of pages to the document once. */
export function injectPagesStyles(doc: Document): void {
  if (doc.getElementById("cz-pages-styles")) return;
  const style = doc.createElement("style");
  style.id = "cz-pages-styles";
  style.textContent = CSS;
  (doc.head ?? doc.documentElement).appendChild(style);
}

/** The controls around the pages. */
export interface Chrome {
  bar: HTMLElement;
  back: HTMLButtonElement;
  contents: HTMLButtonElement;
  pos: HTMLElement;
  prev: HTMLButtonElement;
  next: HTMLButtonElement;
  note: HTMLElement;
  panel: HTMLElement;
  panelTitle: HTMLElement;
  query: HTMLInputElement;
  list: HTMLElement;
  none: HTMLElement;
  foot: HTMLElement;
  footPrev: HTMLButtonElement;
  footNext: HTMLButtonElement;
}

const FIND = "Find in this version";

export function buildChrome(doc: Document): Chrome {
  const button = (text: string, label?: string) =>
    h(doc, "button", { text, attrs: { type: "button", ...(label ? { "aria-label": label } : {}) } });
  const back = button("‹ Back");
  const contents = button("Contents");
  contents.setAttribute("aria-expanded", "false");
  const pos = h(doc, "span", { class: "cz-pagepos", attrs: { "aria-live": "polite" } });
  const prev = button("‹", "Previous page");
  const next = button("›", "Next page");
  // Back after Contents: when it goes away, nothing takes its place under a second click.
  const bar = h(doc, "nav", { class: "cz-pagebar", attrs: { lang: "en", "aria-label": "Pages" } }, contents, back, pos, prev, next);
  const note = h(doc, "p", { class: "cz-page-note", attrs: { lang: "en", role: "status" } });
  note.hidden = true;
  const panelTitle = h(doc, "h2", { class: "cz-page-title", text: "Contents", attrs: { lang: "en", tabindex: "-1" } });
  const query = h(doc, "input", { attrs: { lang: "en", type: "search", placeholder: FIND, "aria-label": FIND, autocomplete: "off" } });
  const list = h(doc, "ul");
  const none = h(doc, "p", { class: "cz-page-note", text: "Nothing found", attrs: { lang: "en", role: "status" } });
  const panel = h(doc, "div", { class: "cz-contents" }, panelTitle, query, list, none);
  const footPrev = button("");
  const footNext = button("");
  footNext.className = "cz-foot-next";
  const foot = h(doc, "div", { class: "cz-pagefoot" }, footPrev, footNext);
  return { bar, back, contents, pos, prev, next, note, panel, panelTitle, query, list, none, foot, footPrev, footNext };
}

/** A link that opens a place; its address lets it open in a new tab and be copied. */
function goLink(doc: Document, place: PagePlace, href: (p: PagePlace) => string, cls: string): HTMLAnchorElement {
  return h(doc, "a", { class: cls, attrs: { href: href(place), [GO]: placeTarget(place) } });
}

/** Draws the list in Contents: the pages under their group headings, and under a page the parts that were found. */
export function drawContents(ui: Chrome, found: readonly Found[], current: string, href: (p: PagePlace) => string): void {
  const doc = ui.list.ownerDocument;
  const rows: HTMLElement[] = [];
  let group = "";
  for (const f of found) {
    const g = f.page.group ?? "";
    if (g !== group && g) rows.push(h(doc, "li", { class: "cz-contents-group", text: g }));
    group = g;
    const page = goLink(doc, { page: f.page.id }, href, "cz-contents-page");
    page.textContent = f.page.title;
    if (f.page.id === current) page.setAttribute("aria-current", "page");
    const row = h(doc, "li", {}, page);
    for (const p of f.parts) {
      const part = goLink(doc, { page: f.page.id, part: p.name }, href, "cz-contents-part");
      if (p.heading) part.append(h(doc, "b", { text: p.heading }));
      part.append(h(doc, "span", { text: p.excerpt }));
      row.append(part);
    }
    rows.push(row);
  }
  ui.list.replaceChildren(...rows);
  ui.none.hidden = found.length > 0;
}
