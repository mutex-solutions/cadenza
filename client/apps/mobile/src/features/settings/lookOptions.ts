import { SCHEMES, STYLES, type SchemeId, type StyleId } from "@cadenza/tokens";
import type { Swatch } from "../../ui/SwatchPicker";

/** The Style picker's tiles: the six styles with their four swatches. */
export const STYLE_SWATCHES: readonly Swatch<StyleId>[] = STYLES.map((s) => ({ id: s.id, name: s.name, colors: s.swatches }));

/** The names of the colours of Terminal in one mode (Alucard in light, Dracula in dark). */
export const schemeNames = (mode: "light" | "dark"): { value: SchemeId; label: string }[] =>
  SCHEMES.map((s) => ({ value: s.id, label: s[mode].name }));
