import { contrast, mix } from "../color.ts";
import { resolve, type ResolvedColors } from "../mixes.ts";
import type { Scheme } from "../schemes.ts";

/** WCAG AA for normal text. */
const MIN_CONTRAST = 4.5;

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
  // Tinted request and state cards.
  [["ink", "pencilText"], ["pencilSoft"]],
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

/** Every pair in a scheme that falls under MIN_CONTRAST; empty when the scheme is readable. */
export function contrastFailures(scheme: Scheme): ContrastFailure[] {
  const out: ContrastFailure[] = [];
  for (const mode of ["light", "dark"] as const) {
    const c = resolve(scheme[mode].colors);
    const check = (text: string, on: string, fg: string, bg: string) => {
      const ratio = contrast(fg, bg);
      if (ratio < MIN_CONTRAST) out.push({ scheme: scheme.id, mode, text, on, ratio: Math.round(ratio * 100) / 100 });
    };
    for (const [texts, surfaces] of PAIRS) for (const t of texts) for (const s of surfaces) check(t, s, c[t], c[s]);
    check("onPencil", "pencil", onPencil(c, mode === "dark"), c.pencil);
    check("disabled answer", "sheet3", mix(c.text2, 0.8, c.ink), c.sheet3);
    // Quiet text on the pencil tint: a selected row, a request card (they set --muted to this mix).
    check("muted on the tint", "pencilSoft", mix(c.text2, 0.8, c.ink), c.pencilSoft);
    // An agent badge: its accent mixed toward ink, on a tint of the same accent (library.css .agent).
    for (const a of ["a1", "a2", "a3"] as const) check(`${a} badge`, `${a} tint`, mix(c[a], 0.8, c.ink), mix(c[a], 0.14, c.sheet));
  }
  return out;
}
