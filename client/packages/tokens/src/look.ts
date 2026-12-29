import { DEFAULT_FONT_PAIR, DEFAULT_SCHEME, DEFAULT_STYLE, FONT_PAIR_IDS, SCHEME_IDS, STYLE_IDS } from "./ids.ts";
import type { FontPairId, SchemeId, StyleId } from "./ids.ts";

/** The attributes on <html> that pick the look; the stylesheet from themeCss() follows them. */
export const THEME_ATTRS = { scheme: "data-scheme", mode: "data-mode", font: "data-font", style: "data-style" } as const;

/** Auto follows the device; Light and Dark stay put. */
export type Appearance = "auto" | "light" | "dark";

export const APPEARANCES: readonly { id: Appearance; name: string }[] = [
  { id: "auto", name: "System" },
  { id: "light", name: "Light" },
  { id: "dark", name: "Dark" },
];

/** What the reader picked under Theme. */
export interface Look {
  /** The Style (Terminal takes the scheme and font pair; the others bring their own). */
  style: StyleId;
  scheme: SchemeId;
  font: FontPairId;
  appearance: Appearance;
}

/** @internal Exported for its tests. */
export const DEFAULT_LOOK: Look = { style: DEFAULT_STYLE, scheme: DEFAULT_SCHEME, font: DEFAULT_FONT_PAIR, appearance: "auto" };

const known = <T extends string>(ids: readonly T[], saved: unknown, fallback: T): T => ids.find((id) => id === saved) ?? fallback;

/** Reads a saved look (JSON), keeping only known values so an old or broken save falls back to the defaults. */
export function readLook(saved: string | null | undefined): Look {
  let raw: Partial<Record<keyof Look, unknown>> = {};
  try {
    raw = saved ? ((JSON.parse(saved) as typeof raw | null) ?? {}) : {};
  } catch {
    return DEFAULT_LOOK;
  }
  return {
    style: known(STYLE_IDS, raw.style, DEFAULT_LOOK.style),
    scheme: known(SCHEME_IDS, raw.scheme, DEFAULT_LOOK.scheme),
    font: known(FONT_PAIR_IDS, raw.font, DEFAULT_LOOK.font),
    appearance: APPEARANCES.some((a) => a.id === raw.appearance) ? (raw.appearance as Appearance) : DEFAULT_LOOK.appearance,
  };
}

/** The parts of a look from another device that this app knows: one with a newer version may have more. */
export function knownLook(from: Readonly<Record<string, unknown>>): Partial<Look> {
  return Object.fromEntries(Object.entries(readLook(JSON.stringify(from))).filter(([part, id]) => from[part] === id));
}

/** Light or dark for this look, given whether the device prefers dark. */
export function modeOf(look: Look, prefersDark: boolean): "light" | "dark" {
  if (look.appearance === "auto") return prefersDark ? "dark" : "light";
  return look.appearance;
}
