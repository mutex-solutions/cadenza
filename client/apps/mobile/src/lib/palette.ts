/**
 * The Terminal style's Cadenza scheme, light and dark: the mock's
 * `[data-skin="terminal"][data-term="cadenza"]` (app-mobile.html). A scheme
 * is a few base colours; the quiet fills and lines are mixed from them the
 * way the mock's CSS does (`color-mix(in srgb, …)`), so every screen reads
 * the same names and a scheme never has to list them all. The schemes come
 * from @cadenza/tokens, shared with the web app.
 */
import { SCHEMES } from "@cadenza/tokens";

export interface Colors {
  bg: string;
  /** Cards, groups, sheets and the search box. */
  sheet: string;
  /** Chips, thumbnails and pressed rows (the mock's --sheet2). */
  sheet2: string;
  /** Segmented controls and quiet buttons (the mock's --sheet3). */
  surface: string;
  line: string;
  lineStrong: string;
  text: string;
  text2: string;
  muted: string;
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
  /** The selected segment's fill. */
  segment: string;
  scrim: string;
  /** Agent badges: Claude Code, Codex, Gemini. */
  agents: { a1: string; a2: string; a3: string };
}

/** The base colours of one scheme in one mode (the mock's TERMS rows), from the shared tokens. */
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

/** Every colour the app uses, mixed from a scheme's base like the mock's CSS. */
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
    segment: dark ? "#3A3A3A" : b.sheet,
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

/** Appearance: follow the phone, or always light or dark (Settings → Appearance). */
export type Appearance = "auto" | "light" | "dark";

export const APPEARANCES: readonly { value: Appearance; label: string }[] = [
  { value: "auto", label: "Auto" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
];

/** The colours for an appearance and the phone's own scheme. */
export function colorsFor(
  appearance: Appearance,
  system: "light" | "dark" | null | undefined,
): { colors: Colors; scheme: "light" | "dark" } {
  const scheme = appearance === "auto" ? (system === "dark" ? "dark" : "light") : appearance;
  return { colors: scheme === "dark" ? dark : light, scheme };
}

/** An agent's badge colour, like the mock's `.agent[data-a]`: Claude Code, Codex, Gemini, others plain. */
export function agentColor(colors: Colors, agent: string): string {
  const a = agent.toLowerCase();
  if (a.startsWith("claude")) return colors.agents.a1;
  if (a.startsWith("codex")) return colors.agents.a2;
  if (a.startsWith("gemini")) return colors.agents.a3;
  return colors.text2;
}
