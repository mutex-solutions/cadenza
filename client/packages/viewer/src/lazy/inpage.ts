// The app's side of a web page drawn in the page: it follows the height the page's frame reports, hands the frame the
// reader's colors and fonts, and keeps the choice between My theme and Original. Nothing but numbers and yes/no comes
// out of the frame; nothing but colors, font names, sizes and the app's own font files goes in.
import { h } from "../dom.ts";
import { keptPageLook } from "../page-look.ts";
import type { InPage, InPageArgs, PageLookName } from "../types.ts";
import { MAX_HEIGHT, PageHeight, type Step } from "./page-height.ts";

/** Where the choice is kept when the host keeps none itself: this browser. */
const inBrowser = keptPageLook(() => globalThis.localStorage);

/** A frame that has not said its height by then is shown as it is. */
const SHOW_AFTER_MS = 1500;
/** The most font data handed to one page. */
const FONT_BYTES = 400 * 1024;

/** The look of the screen around a page, as the frame gets it. */
export interface Look {
  colors: Record<(typeof COLORS)[number], string>;
  font: string;
  mono: string;
  /** Text size and line height, in pixels. */
  size: number;
  line: number;
  radius: string;
  dark: boolean;
}

const COLORS = ["bg", "surface", "line", "text", "muted", "accent", "good", "bad", "warn"] as const;

/** The viewer's own light colors: what Original gives a page that names the variables. */
const PLAIN: Look = {
  colors: {
    bg: "#fff",
    surface: "#f6f7f9",
    line: "#dfe3e8",
    text: "#1b1f24",
    muted: "#5d6875",
    accent: "#0b6bcb",
    good: "#1a7f4b",
    bad: "#c62828",
    warn: "#9a6700",
  },
  font: "system-ui,sans-serif",
  mono: "ui-monospace,SFMono-Regular,Consolas,monospace",
  size: 16,
  line: 24,
  radius: "10px",
  dark: false,
};

/** A color as browsers write a computed one; anything else is not passed on. */
export function safeColor(value: string, fallback: string): string {
  const v = value.trim();
  return /^(#[0-9a-f]{3,8}|(rgba?|hsla?|color|oklch|oklab|lab|lch)\([-+0-9a-z.,%/ ]{1,80}\))$/i.test(v) ? v : fallback;
}

/** A list of font families: names, quotes and commas only. */
export function safeFont(value: string, fallback: string): string {
  const v = value.replace(/[^A-Za-z0-9 ,'"_.-]/g, "").trim();
  return v && v.length <= 400 ? v : fallback;
}

const number = (value: string, fallback: number, min: number, max: number) => {
  const n = parseFloat(value);
  return Number.isFinite(n) && n >= min && n <= max ? Math.round(n * 100) / 100 : fallback;
};

/** How light a computed color is, 0 to 1; -1 when it can't be read. */
function lightness(color: string): number {
  const [r, g, b] = /^rgba?\(/.test(color) ? (color.match(/[\d.]+/g) ?? []).map(Number) : [];
  return r === undefined || g === undefined || b === undefined ? -1 : (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255;
}

/** Reads what the screen around `box` really uses, from the styles the browser computed for it. */
export function readLook(box: HTMLElement): Look {
  const doc = box.ownerDocument;
  const view = doc.defaultView;
  if (!view) return PLAIN;
  // Markdown text is what a page should read like.
  const probe = h(doc, "div", { class: "cz-md", attrs: { hidden: "", "aria-hidden": "true" } });
  box.appendChild(probe);
  try {
    const cs = view.getComputedStyle(probe);
    const font = safeFont(cs.fontFamily, PLAIN.font);
    const size = number(cs.fontSize, PLAIN.size, 8, 40);
    const line = number(cs.lineHeight, Math.round(size * 1.5), size, size * 3);
    const colors = { ...PLAIN.colors };
    for (const name of COLORS) {
      probe.style.color = `var(--_${name})`;
      colors[name] = safeColor(view.getComputedStyle(probe).color, PLAIN.colors[name]);
    }
    // The page lies on what is really painted behind it, which need not be the color of the viewer's own boxes.
    for (let el: HTMLElement | null = box; el; el = el.parentElement) {
      const behind = view.getComputedStyle(el).backgroundColor;
      if (!behind || behind === "transparent" || /,\s*0\)$/.test(behind)) continue;
      colors.bg = safeColor(behind, colors.bg);
      break;
    }
    probe.style.fontFamily = "var(--_mono)";
    probe.style.borderTopLeftRadius = "var(--_r)";
    const after = view.getComputedStyle(probe);
    const bg = lightness(colors.bg);
    return {
      colors,
      font,
      mono: safeFont(after.fontFamily, PLAIN.mono),
      size,
      line,
      radius: `${number(after.borderTopLeftRadius, 10, 0, 40)}px`,
      dark: bg >= 0 && bg < lightness(colors.text),
    };
  } finally {
    probe.remove();
  }
}

const FIT = "html[data-cz-fit]{overflow-y:hidden!important}";

const vars = (l: Look) =>
  COLORS.map((name) => `--cz-${name}:${l.colors[name]}`).join(";") + `;--cz-font:${l.font};--cz-mono:${l.mono};--cz-radius:${l.radius}`;

/**
 * The style a page starts with. Its rules are in a layer and weigh nothing, so whatever the page says itself wins.
 * Original keeps the browser's plain light page (white comes from the frame, so a background the page gives its body
 * fills it), and still names the variables for a page that uses them.
 */
export function lookCss(look: Look, original: boolean, fonts = "", chosen = false): string {
  if (original) return `@layer cz-base{:where(:root){${vars(PLAIN)};color-scheme:light}}${FIT}`;
  return (
    fonts +
    `@layer cz-base{:where(:root){--cz-theme:${chosen ? 2 : 1};${vars(look)};color-scheme:${look.dark ? "dark" : "light"}}` +
    `:where(html){background:var(--cz-bg);color:var(--cz-text);font:${look.size}px/${look.line}px var(--cz-font);-webkit-text-size-adjust:100%}` +
    ":where(body){margin:0;overflow-wrap:break-word}" +
    ":where(a){color:var(--cz-accent)}" +
    ":where(h1,h2,h3,h4){line-height:1.25}" +
    ":where(code,kbd,samp,pre){font-family:var(--cz-mono);font-size:.875em}" +
    ":where(pre){background:var(--cz-surface);border:1px solid var(--cz-line);border-radius:var(--cz-radius);padding:10px;overflow-x:auto}" +
    ":where(table){border-collapse:collapse}" +
    ":where(th,td){border-bottom:1px solid var(--cz-line);padding:.5em .75em;text-align:start;vertical-align:top}" +
    ":where(th){color:var(--cz-muted);font-weight:500}" +
    ":where(hr){border:0;border-top:1px solid var(--cz-line)}" +
    ":where(blockquote){margin-inline:0;padding-inline-start:.875em;border-inline-start:3px solid var(--cz-line);color:var(--cz-muted)}" +
    ":where(img,video){max-width:100%;height:auto}" +
    // Text and shapes that leave their color to the browser would be black on a dark page.
    ":where(svg:not([fill])){fill:currentColor}" +
    ":where(button,input,select,textarea){font:inherit}}" +
    FIT
  );
}

const families = (list: string) => list.split(",").map((name) => name.trim().replace(/^["']|["']$/g, ""));

function dataUrl(view: Window & typeof globalThis, blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new view.FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(new Error("font not read"));
    reader.readAsDataURL(blob);
  });
}

const tight = (text: string) => text.replace(/\s+/g, "").toLowerCase();

/**
 * The reader's fonts as the frame can take them: the app's own font files as data, since a page may load nothing.
 * Only families the look names, only files the app's own stylesheets name and this browser has already loaded
 * (`loaded`). Empty when there are none.
 */
export async function fontCss(
  doc: Document,
  look: Look,
  loaded: (family: string, range: string) => boolean,
  load: (url: string) => Promise<Blob>,
): Promise<string> {
  const view = doc.defaultView as (Window & typeof globalThis) | null;
  if (!view) return "";
  const named = new Set([...families(look.font), ...families(look.mono)]);
  const out: string[] = [];
  let bytes = 0;
  for (const sheet of Array.from(doc.styleSheets)) {
    let rules: CSSRule[];
    try {
      rules = Array.from(sheet.cssRules);
    } catch {
      continue; // A sheet from elsewhere can't be read.
    }
    for (const rule of rules) {
      const style = (rule as CSSFontFaceRule).style;
      if (!rule.cssText.startsWith("@font-face") || !style) continue;
      const family = families(style.getPropertyValue("font-family"))[0] ?? "";
      if (!named.has(family) || safeFont(family, "") !== family) continue;
      const url = /url\(\s*["']?([^"')]+)["']?\s*\)/.exec(style.getPropertyValue("src"))?.[1];
      // A stand-in made of a font of the device has no file and is copied as it is.
      if (!url) {
        if (!/[{}<>]/.test(rule.cssText.replace(/^@font-face\s*\{|\}\s*$/g, ""))) out.push(rule.cssText);
        continue;
      }
      const range = style.getPropertyValue("unicode-range").replace(/[^0-9A-Fa-fU+?, -]/g, "");
      if (style.getPropertyValue("font-style").includes("italic") || !loaded(family, range)) continue;
      try {
        const blob = await load(new URL(url, sheet.href ?? doc.baseURI).href);
        if (bytes + blob.size > FONT_BYTES) continue;
        const data = await dataUrl(view, blob);
        if (!/^data:[a-z0-9/+.-]*;base64,[A-Za-z0-9+/=]+$/.test(data)) continue;
        bytes += blob.size;
        const weight = safeFont(style.getPropertyValue("font-weight"), "400");
        out.push(
          `@font-face{font-family:"${family}";src:url(${data});font-weight:${weight};font-style:normal;font-display:swap${range ? `;unicode-range:${range}` : ""}}`,
        );
      } catch {
        // Without the file the family's name still stands, then the device's fonts.
      }
    }
  }
  return out.join("");
}

function appFonts(doc: Document, look: Look): Promise<string> {
  const view = doc.defaultView;
  if (!view || !doc.fonts) return Promise.resolve("");
  const have = Array.from(doc.fonts)
    .filter((face) => face.status === "loaded")
    .map((face) => `${tight(face.family.replace(/["']/g, ""))}|${tight(face.unicodeRange)}`);
  const loaded = (family: string, range: string) => have.includes(`${tight(family)}|${tight(range || "U+0-10FFFF")}`);
  const load = (url: string) =>
    view.fetch(url, { cache: "force-cache" }).then((r) => (r.ok ? r.blob() : Promise.reject(new Error(String(r.status)))));
  return fontCss(doc, look, loaded, load).catch(() => "");
}

/** The look around a page and the reader's font files; says when either changed. */
function watchLook(a: InPageArgs, changed: () => void): { look: () => Look; fonts: () => string } {
  const { doc, wrap } = a;
  const view = doc.defaultView;
  let look = readLook(wrap);
  let fonts = "";
  let gone = false;
  const fontsFor = (l: Look) =>
    void appFonts(doc, l).then((text) => {
      if (gone || l !== look || text === fonts) return;
      fonts = text;
      changed();
    });
  fontsFor(look);
  // A font that arrives later is handed on then.
  const arrived = () => fontsFor(look);
  doc.fonts?.addEventListener?.("loadingdone", arrived);

  // The look around the page changed: the theme, light or dark, the font or the text size.
  const again = () => {
    if (gone) return;
    const next = readLook(wrap);
    if (JSON.stringify(next) === JSON.stringify(look)) return;
    if (next.font !== look.font || next.mono !== look.mono) fonts = "";
    look = next;
    fontsFor(look);
    changed();
  };
  const seen = view && typeof view.MutationObserver === "function" ? new view.MutationObserver(again) : undefined;
  seen?.observe(doc.documentElement, { attributes: true });
  if (doc.head) seen?.observe(doc.head, { childList: true, subtree: true, characterData: true });
  const dark = view?.matchMedia?.("(prefers-color-scheme: dark)");
  dark?.addEventListener?.("change", again);
  view?.addEventListener("cz-look", again);
  a.cleanups.push(() => {
    gone = true;
    seen?.disconnect();
    dark?.removeEventListener?.("change", again);
    view?.removeEventListener("cz-look", again);
    doc.fonts?.removeEventListener?.("loadingdone", arrived);
  });
  return { look: () => look, fonts: () => fonts };
}

/** My theme and Original, at the start of the line under a page. */
function lookSwitch(a: InPageArgs, choose: (to: PageLookName) => void) {
  const mine = h(a.doc, "button", { class: "cz-button", text: "My theme", attrs: { type: "button" } });
  const original = h(a.doc, "button", { class: "cz-button", text: "Original", attrs: { type: "button" } });
  const pick = h(
    a.doc,
    "div",
    { class: "cz-page-look", attrs: { role: "group", "aria-label": "How this page looks", hidden: "" } },
    mine,
    original,
  );
  a.line.prepend(pick);
  mine.addEventListener("click", () => choose("theme"));
  original.addEventListener("click", () => choose("original"));
  return (mode: PageLookName, offered: boolean) => {
    mine.setAttribute("aria-pressed", String(mode === "theme"));
    original.setAttribute("aria-pressed", String(mode === "original"));
    pick.hidden = !offered;
  };
}

/** What the frame said of its page, read as yes or no. */
function flags(data: object) {
  const d = data as Record<string, unknown>;
  const yes = (name: string) => d[name] === true;
  const to = typeof d.to === "number" && Number.isFinite(d.to) ? Math.max(-MAX_HEIGHT, Math.min(MAX_HEIGHT, d.to)) : undefined;
  const page = { want: d.want, at: d.at, to, wide: yes("wide"), own: yes("own"), colors: yes("colors"), scheme: yes("scheme") };
  return { ...page, snug: yes("snug"), veil: yes("veil") };
}

/** What a page said of itself so far, and where showing it stands. */
interface State {
  own: boolean;
  colors: boolean;
  scheme: boolean;
  wide: boolean;
  waits: boolean;
  quiet: boolean;
  full: boolean;
  gone: boolean;
}

/** Follows the height the frame reports: sets it, lets the page scroll inside where it must, and says when it is quiet. */
function follow(a: InPageArgs, is: State, quiet: () => void) {
  const view = a.doc.defaultView;
  let height: PageHeight | undefined;
  let fit = true;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const wantFit = () => {
    const next = !(is.full || height?.fixed || height?.capped);
    if (next !== fit) a.post({ fit: (fit = next) });
  };
  const apply = (step: Step) => {
    if (step.height !== undefined) {
      if (step.height) a.wrap.style.setProperty("--cz-page-h", `${step.height}px`);
      else a.wrap.style.removeProperty("--cz-page-h");
      // The frame measures again at its new height, also where the browser holds back its resize event.
      a.post({ at: step.height });
    }
    if (step.wait !== undefined && !timer && view)
      timer = view.setTimeout(() => {
        timer = undefined;
        if (!is.gone && height) apply(height.flush(Date.now()));
      }, step.wait);
    wantFit();
    // Once quiet it stays so for showing, also when it had to wait for its own look first.
    is.quiet = is.quiet || !!step.settled || !!height?.capped;
    quiet();
  };
  a.cleanups.push(() => {
    if (timer) view?.clearTimeout(timer);
  });
  return {
    start: (px: number) => void (height = new PageHeight(px)),
    started: () => !!height,
    /** The page scrolls inside its place, so Full screen has something to give. */
    inside: () => !!(height?.fixed || height?.capped || height?.filled),
    wantFit,
    take(want: unknown, at: unknown, snug: boolean, veil: boolean) {
      if (!height) return;
      // A frame that fills the screen has no height to follow.
      if (is.full) return quiet();
      const step = veil ? height.fix() : height.take(want, at, Date.now());
      // A page a little shorter than its place keeps it; it is no screen of its own.
      if (snug) height.filled = false;
      apply(step);
    },
  };
}

/** The frame's own light or dark (a page with rules for both follows it in Original too), and the white Original stands on. */
function tint(frame: HTMLIFrameElement, dark: boolean, original: boolean) {
  frame.style.colorScheme = dark ? "dark" : "light";
  frame.style.background = original && !dark ? "#fff" : "";
}

/** The reader tapped a link to a place in the page: the post scrolls so that the place, this far down the frame, is at the top. */
function jump(a: InPageArgs, to: number) {
  const view = a.doc.defaultView;
  const dy = a.frame.getBoundingClientRect().top + to - 8;
  if (a.scroller) a.scroller.by(dy - a.scroller.top());
  else view?.scrollBy?.({ top: dy, behavior: "instant" });
}

/** Runs `late` when the page had its time to say how tall it is. */
function afterAMoment(a: InPageArgs, late: () => void) {
  const view = a.doc.defaultView;
  if (!view) return late();
  const t = view.setTimeout(late, SHOW_AFTER_MS);
  a.cleanups.push(() => view.clearTimeout(t));
}

/** Runs one web page in the page: see the top of this file. */
export function inPage(a: InPageArgs): InPage {
  const { wrap, frame, full, line, post } = a;
  const store = a.store ?? inBrowser;
  let css = "";
  let chosen = store.get(a.sha);
  let mode: PageLookName = chosen ?? "theme";
  let shown = false;
  const is: State = { own: false, colors: false, scheme: false, wide: false, waits: false, quiet: false, full: false, gone: false };

  const build = () => lookCss(around.look(), mode === "original", around.fonts(), chosen === "theme");
  const draw = () => {
    const offered = is.own || is.colors || !!chosen;
    mark(mode, offered);
    full.hidden = !(is.full || is.wide || tall.inside());
    line.hidden = !offered && full.hidden;
    tint(frame, around.look().dark && (mode === "theme" || is.scheme), mode === "original");
  };
  const send = () => {
    if (is.gone) return;
    const next = build();
    if (next !== css) post({ css: (css = next) });
    draw();
  };
  const show = () => {
    if (shown || is.waits) return;
    shown = true;
    wrap.classList.remove("cz-measuring");
    wrap.querySelector(".cz-loading")?.remove();
  };
  const around = watchLook(a, send);
  const mark = lookSwitch(a, (to) => {
    if (mode === to && chosen === to) return;
    mode = chosen = to;
    store.set(a.sha, to);
    send();
  });
  const tall = follow(a, is, () => {
    if (is.quiet) show();
    draw();
  });
  a.cleanups.push(() => (is.gone = true));
  draw();
  return {
    css: () => (css = build()),
    placed() {
      tall.start(Math.round(frame.getBoundingClientRect().height));
      afterAMoment(a, () => {
        is.waits = false;
        show();
      });
    },
    say(data) {
      if (is.gone || !tall.started() || typeof data !== "object" || data === null) return;
      const d = flags(data);
      if (d.to !== undefined) return jump(a, d.to);
      Object.assign(is, { wide: d.wide, colors: is.colors || d.colors, scheme: is.scheme || d.scheme, waits: false });
      // A page with a design meant as one is shown as its author made it, once, unless the reader chose.
      if (d.own && !is.own) {
        is.own = true;
        if (!chosen && mode === "theme") {
          mode = "original";
          // Shown with the answer to this, in its own look.
          is.waits = !shown;
          send();
        }
      }
      if (is.full) show();
      tall.take(d.want, d.at, d.snug, d.veil);
    },
    full(on) {
      is.full = on;
      if (on) show();
      tall.wantFit();
      draw();
    },
  };
}
