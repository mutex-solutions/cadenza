import { contrast, mix } from "../color.ts";
import { resolve, type ResolvedColors } from "../mixes.ts";
import { SCHEMES, type Scheme } from "../schemes.ts";
import type { Style } from "../styles.ts";

/** WCAG AA for normal text. */
const MIN_CONTRAST = 4.5;
/** WCAG AA for the edge of a control: a text field, a switch that is off, the ring of a choice. */
const MIN_EDGE = 3;

/** Text on a filled accent button: white in light mode, the page colour in dark mode. */
function onPencil(c: ResolvedColors, dark: boolean): string {
  return dark ? c.bg : "#FFFFFF";
}

type Name = keyof ResolvedColors;

/** Which text colours sit on which surfaces in the app. */
const PAIRS: readonly [Name[], Name[]][] = [
  [
    ["ink", "text2", "muted", "pencilText", "good", "bad", "warn"],
    ["sheet", "bg"],
  ],
  [
    ["ink", "text2"],
    ["sheet2", "sheet3"],
  ],
  // The sidebar beside an artifact.
  [["muted"], ["sheet2"]],
  // Tinted request and state cards.
  [["ink", "pencilText", "bad"], ["pencilSoft"]],
  [["ink", "good"], ["goodSoft"]],
  [["ink", "bad"], ["badSoft"]],
  [["ink", "warn"], ["warnSoft"]],
  // Agent badges.
  [["a1", "a2", "a3"], ["sheet"]],
];

export interface ContrastFailure {
  scheme: string;
  mode: "light" | "dark";
  text: string;
  on: string;
  ratio: number;
}

/** A changed line's tint in a diff, over the card: sheet on the web, sheet2 on the phone (viewer/src/styles.ts, --_add and --_del). */
const DIFF = {
  light: { added: ["#1A7F4B", 0.12], removed: ["#C62828", 0.12] },
  dark: { added: ["#5FD3A0", 0.14], removed: ["#F28B8B", 0.14] },
} as const;

/** Every pair of one look in one mode that falls under its minimum. */
function failures(look: string, mode: "light" | "dark", c: ResolvedColors): ContrastFailure[] {
  const out: ContrastFailure[] = [];
  const check = (text: string, on: string, fg: string, bg: string, min = MIN_CONTRAST) => {
    const ratio = contrast(fg, bg);
    if (ratio < min) out.push({ scheme: look, mode, text, on, ratio: Math.round(ratio * 100) / 100 });
  };
  for (const [texts, surfaces] of PAIRS) for (const t of texts) for (const s of surfaces) check(t, s, c[t], c[s]);
  check("onPencil", "pencil", onPencil(c, mode === "dark"), c.pencil);
  check("disabled answer", "sheet3", mix(c.text2, 0.8, c.ink), c.sheet3);
  // Quiet text on the pencil tint: a selected row, a request card (they set --muted to this mix).
  check("muted on the tint", "pencilSoft", mix(c.text2, 0.8, c.ink), c.pencilSoft);
  // An agent badge: its accent mixed toward ink, on a tint of the same accent (library.css .agent).
  for (const a of ["a1", "a2", "a3"] as const) check(`${a} badge`, `${a} tint`, mix(c[a], 0.8, c.ink), mix(c[a], 0.14, c.sheet));
  for (const [line, [tint, weight]] of Object.entries(DIFF[mode])) {
    for (const card of ["sheet", "sheet2"] as const) {
      const bg = mix(tint, weight, c[card]);
      check("ink", `${line} line on ${card}`, c.ink, bg);
      check("line number", `${line} line on ${card}`, mix(c.muted, 0.3, c.ink), bg);
    }
  }
  // The chosen button of a few (ui-web/src/ui.css .seg).
  if (mode === "dark") check("ink", "chosen button", c.ink, mix(c.sheet, 0.76, c.ink));
  for (const s of ["sheet", "bg", "pencilSoft"] as const)
    for (const edge of ["muted", "edge"] as const) check(`${edge} edge`, s, c[edge], c[s], MIN_EDGE);
  check("knob of a switch that is off", "its track", onPencil(c, mode === "dark"), c.edge, MIN_EDGE);
  return out;
}

const MODES = ["light", "dark"] as const;

/** Every pair in a scheme that falls under its minimum; empty when the scheme is readable. */
export function contrastFailures(scheme: Scheme): ContrastFailure[] {
  return MODES.flatMap((mode) => failures(scheme.id, mode, resolve(scheme[mode].colors)));
}

/** The same for a style: its own colours, and the default scheme's for what it doesn't set. */
export function styleFailures(style: Style): ContrastFailure[] {
  return MODES.flatMap((mode) => {
    const own = style[mode];
    const base = (SCHEMES[0] as Scheme)[mode].colors;
    return failures(style.id, mode, { ...resolve({ ...base, ...own }), ...own });
  });
}
