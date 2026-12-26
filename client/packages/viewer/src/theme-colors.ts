/**
 * The reader's colors as charts and diagrams draw with them: read from the page around them, and mixed until they can
 * be read on what they stand on, so every theme works without a list of its own.
 */
type RGB = readonly [red: number, green: number, blue: number];

/** WCAG AA for text. */
const TEXT = 4.5;

/** A computed color as red, green and blue (0 to 255); undefined for one that is see-through or in another form. */
export function parseColor(css: string): RGB | undefined {
  const hex = /^#([\da-f]{3}|[\da-f]{6})$/i.exec(css.trim())?.[1];
  if (hex) {
    const full = hex.length === 3 ? hex.replace(/./g, "$&$&") : hex;
    return [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16)) as unknown as RGB;
  }
  const form = /^(rgba?|color)\((srgb )?([^)]*)\)$/i.exec(css.trim());
  // A browser writes a mixed color as "color(srgb 0.1 0.2 0.3)".
  if (!form || (form[1] === "color") !== Boolean(form[2])) return undefined;
  const [r, g, b, alpha = 1] = (form[3] ?? "").match(/[-\d.e]+/g)?.map(Number) ?? [];
  if (r === undefined || g === undefined || b === undefined || alpha <= 0.5) return undefined;
  const scale = form[2] ? 255 : 1;
  return [r * scale, g * scale, b * scale];
}

const hexOf = (c: RGB) =>
  `#${c
    .map((v) =>
      Math.round(Math.min(255, Math.max(0, v)))
        .toString(16)
        .padStart(2, "0"),
    )
    .join("")}`;

const read = (color: string): RGB => parseColor(color) ?? [0, 0, 0];

function luminance(color: string): number {
  const [r = 0, g = 0, b = 0] = read(color).map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/**
 * WCAG contrast of two colors, 1 to 21.
 * @internal Exported for its tests.
 */
export function contrast(a: string, b: string): number {
  const [x, y] = [luminance(a), luminance(b)];
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

/** `part` of a, the rest b. */
function mix(a: string, part: number, b: string): string {
  const [x, y] = [read(a), read(b)];
  return hexOf([0, 1, 2].map((i) => (x[i] ?? 0) * part + (y[i] ?? 0) * (1 - part)) as unknown as RGB);
}

export interface ThemeColors {
  /** What is painted behind the drawing. */
  bg: string;
  ink: string;
  /** Quiet text and lines. */
  muted: string;
  /** Frames that only divide. */
  line: string;
  surface: string;
  bad: string;
  warn: string;
  dark: boolean;
  /** Eight colors to tell things apart, each readable as text on `bg`, and `bg` as text on it. */
  hues: string[];
  /** A color thinned until the theme's text can be read on it. */
  tint(color: string, part?: number): string;
}

/** The first background behind an element that is not see-through. */
function behind(el: HTMLElement, view: Window): string {
  for (let at: HTMLElement | null = el; at; at = at.parentElement) {
    const color = parseColor(view.getComputedStyle(at).backgroundColor);
    if (color) return hexOf(color);
  }
  return "";
}

const apart = (a: string, b: string) => Math.hypot(...[0, 1, 2].map((i) => (read(a)[i] ?? 0) - (read(b)[i] ?? 0)));

/**
 * The theme's accents and its gray, each the one least like those before it, so the first few are told apart at a glance;
 * then the same nearer the text color, once only look-alikes are left.
 */
function huesOf(accents: string[], gray: string, strong: (color: string) => string, ink: string): string[] {
  const out = accents.slice(0, 1).map(strong);
  let left = [...accents.map(strong), gray];
  let mixed = false;
  while (out.length < 8) {
    const far = (hue: string) => Math.min(...out.map((o) => apart(o, hue)));
    const next = left.reduce((a, b) => (far(b) > far(a) ? b : a));
    if (!mixed && far(next) < 30) {
      mixed = true;
      left = [...left, ...accents.map((a) => strong(mix(a, 0.6, ink)))];
    } else out.push(next);
  }
  return out;
}

/** How much larger than usual the reader's text is, 1 or more: the apps set it on the root, the phone at 17 px. */
export function textScale(el: HTMLElement): number {
  const px = parseFloat(el.ownerDocument.defaultView?.getComputedStyle(el.ownerDocument.documentElement).fontSize ?? "");
  return Math.max(1, (px || 0) / 17);
}

/** Reads the colors around `el`. The viewer's own light ones stand in for what the page does not say. */
export function themeColors(el: HTMLElement): ThemeColors {
  const view = el.ownerDocument.defaultView ?? window;
  // The browser works out what a variable means: some are mixed from others.
  const probe = el.appendChild(el.ownerDocument.createElement("i"));
  const color = (name: string, instead: string) => {
    probe.style.color = `var(--cz-${name},var(--_${name},${instead}))`;
    const found = parseColor(view.getComputedStyle(probe).color);
    return found ? hexOf(found) : instead;
  };
  const named = {
    bg: color("bg", "#ffffff"),
    ink: color("text", "#1b1f24"),
    muted: color("muted", "#5d6875"),
    line: color("line", "#dfe3e8"),
    surface: color("surface", "#f6f7f9"),
    bad: color("bad", "#c62828"),
    warn: color("warn", "#9a6700"),
  };
  const accent = color("accent", "#0b6bcb");
  const good = color("good", "#1a7f4b");
  // An older phone app has no a1 to a3.
  const accents = [accent, color("a1", named.warn), color("a2", good), color("a3", named.bad), named.warn, named.bad];
  probe.remove();
  const bg = behind(el, view) || named.bg;
  const { ink } = named;
  const strong = (c: string) => {
    let part = 1;
    while (part > 0.05 && contrast(mix(c, part, ink), bg) < TEXT) part -= 0.05;
    return mix(c, part, ink);
  };
  const tint = (c: string, part = 0.18) => {
    while (part > 0.02 && contrast(ink, mix(c, part, bg)) < TEXT) part -= 0.02;
    return mix(c, part, bg);
  };
  const muted = strong(named.muted);
  return {
    ...named,
    bg,
    muted,
    surface: tint(named.surface, 1),
    dark: luminance(ink) > luminance(bg),
    hues: huesOf(accents, muted, strong, ink),
    tint,
  };
}

/** Black or white, whichever reads better on a color. */
export const textOn = (color: string) => (contrast(color, "#111111") >= contrast(color, "#ffffff") ? "#111111" : "#ffffff");

/** Series of a chart, and the two ends of a scale. The faint line color can't be told from the page. */
export function seriesColors(c: ThemeColors): { category: string[]; ramp: string[] } {
  return { category: c.hues, ramp: [mix(c.ink, 0.3, c.bg), c.ink] };
}
