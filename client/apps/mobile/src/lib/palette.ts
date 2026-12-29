/**
 * The app's colours for each look. A scheme (from @cadenza/tokens, shared with
 * the web app) is a few base colours; the quiet fills and lines are mixed from
 * them like CSS `color-mix(in srgb, …)`, so every screen reads the same names
 * and a scheme never has to list them all.
 */
import {
  FONT_PAIRS,
  knownLook,
  SCHEMES,
  styleById,
  TEXT_SIZES,
  type FontPairId,
  type SchemeId,
  type Style,
  type StyleId,
  type TextSize,
} from "@cadenza/tokens";

export interface Colors {
  bg: string;
  /** Cards, groups, sheets and the search box. */
  sheet: string;
  /** Chips, thumbnails and pressed rows. */
  sheet2: string;
  /** Segmented controls and quiet buttons. */
  surface: string;
  line: string;
  lineStrong: string;
  text: string;
  text2: string;
  muted: string;
  /** The edge of a field and the track of a switch that is off. */
  edge: string;
  /** Muted text on a tinted card or a disabled button, where muted is too faint; the web mixes it the same. */
  mutedOnFill: string;
  /** Primary buttons: ink on the page (black in light, near-white in dark). */
  ink: string;
  /** Text on ink. */
  onInk: string;
  /** The accent ("pencil"): needs-you marks, switches, selected options, answering agents. */
  accent: string;
  /** Text on an accent background. */
  accentText: string;
  /** Accent-coloured text on the page. */
  accentInk: string;
  /** Tinted request cards. */
  accentSoft: string;
  danger: string;
  dangerSoft: string;
  good: string;
  goodSoft: string;
  warn: string;
  /** What to read before the first share. */
  warnSoft: string;
  /** The selected segment's fill. */
  segment: string;
  scrim: string;
  /** Agent badges: Claude Code, Codex, Gemini. */
  agents: { a1: string; a2: string; a3: string };
}

/** The base colours of one scheme in one mode, from the shared tokens. */
type SchemeBase = (typeof SCHEMES)[number]["light"]["colors"];

function rgb(hex: string): [number, number, number] {
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)) as [number, number, number];
}

/**
 * `color-mix(in srgb, a pct%, b)` as #RRGGBB.
 * @internal Exported for its tests.
 */
export function mix(a: string, pct: number, b: string): string {
  const [x, y] = [rgb(a), rgb(b)];
  const p = pct / 100;
  const out = x.map((v, i) =>
    Math.round(v * p + (y[i] ?? 0) * (1 - p))
      .toString(16)
      .padStart(2, "0"),
  );
  return `#${out.join("").toUpperCase()}`;
}

/** Every colour the app uses, mixed from a scheme's base. */
function deriveColors(b: SchemeBase, scheme: "light" | "dark"): Colors {
  const dark = scheme === "dark";
  return {
    bg: b.bg,
    sheet: b.sheet,
    sheet2: mix(b.sheet, 94, b.ink),
    surface: mix(b.sheet, 88, b.ink),
    line: mix(b.sheet, 86, b.ink),
    lineStrong: mix(b.sheet, 70, b.ink),
    text: b.ink,
    text2: b.text2,
    muted: b.muted,
    edge: mix(b.muted, 85, b.sheet),
    mutedOnFill: mix(b.text2, 80, b.ink),
    ink: b.ink,
    onInk: dark ? b.sheet : "#FFFFFF",
    accent: b.pencil,
    accentText: dark ? b.bg : "#FFFFFF",
    accentInk: b.pencilText,
    accentSoft: mix(b.pencil, 15, b.sheet),
    danger: b.bad,
    dangerSoft: mix(b.bad, 15, b.sheet),
    good: b.good,
    goodSoft: mix(b.good, 15, b.sheet),
    warn: b.warn,
    warnSoft: mix(b.warn, 15, b.sheet),
    segment: dark ? mix(b.sheet, 76, b.ink) : b.sheet,
    scrim: dark ? "rgba(0,0,0,0.55)" : "rgba(10,10,10,0.32)",
    agents: { a1: b.a1, a2: b.a2, a3: b.a3 },
  };
}

// Terminal · Cadenza, the default scheme; the other nine come with the Colours picker.
function scheme(id: string) {
  const found = SCHEMES.find((x) => x.id === id);
  if (!found) throw new Error(`no colour scheme ${id}`);
  return found;
}
const cadenza = scheme("cadenza");

const light = deriveColors(cadenza.light.colors, "light");
const dark = deriveColors(cadenza.dark.colors, "dark");

/** The parts of the look the phone keeps besides the appearance: Style, and Colours under Terminal. */
export interface LookPrefs {
  style: StyleId;
  scheme: SchemeId;
  /** The font pair under Terminal. */
  font: FontPairId;
  /** Text size: small, default or large (87.5%, 100%, 112.5%). */
  textSize: TextSize;
}

export const DEFAULT_LOOK: LookPrefs = { style: "terminal", scheme: "cadenza", font: "geist", textSize: "m" };

/** A saved look (JSON), keeping only known values so an old or broken save falls back to the default. */
export function readLookPrefs(saved: string | null | undefined): LookPrefs {
  try {
    const raw = saved ? (JSON.parse(saved) as Partial<Record<keyof LookPrefs, unknown>>) : {};
    const style = styleById(typeof raw.style === "string" ? raw.style : null).id;
    const scheme = SCHEMES.find((x) => x.id === raw.scheme)?.id ?? DEFAULT_LOOK.scheme;
    const font = FONT_PAIRS.find((x) => x.id === raw.font)?.id ?? DEFAULT_LOOK.font;
    const textSize = TEXT_SIZES.find((x) => x.id === raw.textSize)?.id ?? DEFAULT_LOOK.textSize;
    return { style, scheme, font, textSize };
  } catch {
    return DEFAULT_LOOK;
  }
}

/** The parts of a synced look this app knows; anything else would leave it without colours or fonts. */
export function knownPrefs(from: Readonly<Record<string, unknown>>): Partial<LookPrefs> {
  const { appearance: _setApart, ...look } = knownLook(from);
  const textSize = TEXT_SIZES.find((x) => x.id === from.textSize)?.id;
  return { ...look, ...(textSize && { textSize }) };
}

/** A Style other than Terminal brings its own neutrals and accent; status and agent colours stay the scheme's. */
function styleColors(st: Style, base: SchemeBase, mode: "light" | "dark"): Colors {
  const c = st[mode];
  const dark = mode === "dark";
  return {
    ...deriveColors(base, mode),
    bg: c.bg,
    sheet: c.sheet,
    sheet2: c.sheet2,
    surface: c.sheet3,
    line: c.line,
    lineStrong: c.lineStrong,
    text: c.ink,
    text2: c.text2,
    muted: c.muted,
    edge: mix(c.muted, 85, c.sheet),
    mutedOnFill: mix(c.text2, 80, c.ink),
    ink: c.ink,
    onInk: dark ? c.sheet : "#FFFFFF",
    accent: c.pencil,
    accentText: dark ? c.bg : "#FFFFFF",
    accentInk: c.pencilText,
    accentSoft: c.pencilSoft,
    segment: dark ? mix(c.sheet, 76, c.ink) : c.sheet,
  };
}

const cache = new Map<string, Colors>();

/**
 * The colours of a look in one mode: Terminal takes the colour scheme, the other styles their own colours.
 * @internal Exported for its tests.
 */
export function lookColors(look: LookPrefs, mode: "light" | "dark"): Colors {
  const key = `${look.style}/${look.scheme}/${mode}`;
  let out = cache.get(key);
  if (!out) {
    const st = styleById(look.style);
    const base = st.takesScheme ? scheme(look.scheme)[mode].colors : cadenza[mode].colors;
    out = st.takesScheme ? deriveColors(base, mode) : styleColors(st, base, mode);
    cache.set(key, out);
  }
  return out;
}

/** Appearance: follow the phone, or always light or dark (Settings → Appearance). */
export type Appearance = "auto" | "light" | "dark";

export const APPEARANCES: readonly { value: Appearance; label: string }[] = [
  { value: "auto", label: "System" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
];

/** The colours for an appearance and the phone's own scheme. */
export function colorsFor(
  appearance: Appearance,
  system: "light" | "dark" | null | undefined,
  look: LookPrefs = DEFAULT_LOOK,
): { colors: Colors; scheme: "light" | "dark" } {
  const mode = appearance === "auto" ? (system === "dark" ? "dark" : "light") : appearance;
  if (look.style === DEFAULT_LOOK.style && look.scheme === DEFAULT_LOOK.scheme)
    return { colors: mode === "dark" ? dark : light, scheme: mode };
  return { colors: lookColors(look, mode), scheme: mode };
}

/** An agent's badge colour: Claude Code, Codex, Gemini, others plain. */
export function agentColor(colors: Colors, agent: string): string {
  const a = agent.toLowerCase();
  if (a.startsWith("claude")) return colors.agents.a1;
  if (a.startsWith("codex")) return colors.agents.a2;
  if (a.startsWith("gemini")) return colors.agents.a3;
  return colors.text2;
}
