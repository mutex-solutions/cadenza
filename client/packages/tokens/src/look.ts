import { DEFAULT_FONT_PAIR, fontPairById, type FontPairId } from "./fonts.ts";
import { DEFAULT_SCHEME, schemeById, type SchemeId } from "./schemes.ts";
import { DEFAULT_STYLE, styleById, type StyleId } from "./styles.ts";

/** Auto follows the device; Light and Dark stay put. */
export type Appearance = "auto" | "light" | "dark";

export const APPEARANCES: readonly { id: Appearance; name: string }[] = [
  { id: "auto", name: "Auto" },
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

/** Reads a saved look (JSON), keeping only known values so an old or broken save falls back to the defaults. */
export function readLook(saved: string | null | undefined): Look {
  let raw: Partial<Record<keyof Look, unknown>> = {};
  try {
    raw = saved ? (JSON.parse(saved) as typeof raw) : {};
  } catch {
    return DEFAULT_LOOK;
  }
  const appearance = APPEARANCES.some((a) => a.id === raw.appearance) ? (raw.appearance as Appearance) : DEFAULT_LOOK.appearance;
  return {
    style: styleById(typeof raw.style === "string" ? raw.style : null).id,
    scheme: schemeById(typeof raw.scheme === "string" ? raw.scheme : null).id,
    font: fontPairById(typeof raw.font === "string" ? raw.font : null).id,
    appearance,
  };
}

/** Light or dark for this look, given whether the device prefers dark. */
export function modeOf(look: Look, prefersDark: boolean): "light" | "dark" {
  if (look.appearance === "auto") return prefersDark ? "dark" : "light";
  return look.appearance;
}
