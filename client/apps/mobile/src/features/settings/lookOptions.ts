import { SCHEMES, STYLES, type SchemeId, type StyleId } from "@cadenza/tokens";
import type { Swatch } from "../../ui/SwatchPicker";

/** The Style picker's tiles: the mock's six skins with their four swatches. */
export const STYLE_SWATCHES: readonly Swatch<StyleId>[] = STYLES.map((s) => ({ id: s.id, name: s.name, colors: s.swatches }));

/**
 * The Colours picker's tiles in one mode: each scheme named for that mode
 * (Alucard in light, Dracula in dark) with its page and accent colours.
 */
export function schemeSwatches(mode: "light" | "dark"): Swatch<SchemeId>[] {
  return SCHEMES.map((s) => {
    const m = s[mode];
    const c = m.colors;
    return { id: s.id, name: m.name, colors: [mode === "dark" ? c.sheet : c.bg, c.pencil, c.a1, c.a2, c.a3] };
  });
}
