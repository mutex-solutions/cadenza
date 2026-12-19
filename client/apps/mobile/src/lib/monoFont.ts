/**
 * The app's fonts: a monospace for the app and a sans for long reading, the
 * pair picked under Settings → Font (ADR-0008; the mock's TFONTS). Geist is
 * the default. The expo-font config plugin in app.json embeds each pair's
 * 400, 500, 600 and 700 weights at build time under these family names on
 * iOS and Android alike.
 */
import type { FontPairId, StyleId } from "@cadenza/tokens";

/** Each pair's family names, as the bundled files name themselves. */
export const FONT_FAMILIES: Record<FontPairId, { mono: string; sans: string }> = {
  geist: { mono: "Geist Mono", sans: "Geist" },
  plex: { mono: "IBM Plex Mono", sans: "IBM Plex Sans" },
  jetbrains: { mono: "JetBrains Mono", sans: "JetBrains Mono" },
  fira: { mono: "Fira Code", sans: "Fira Sans" },
};

/**
 * The faces of the styles other than Terminal (the mock's [data-skin] fonts,
 * @cadenza/tokens STYLES): they set the interface in their sans, and keep a
 * mono for code. The phone draws its interface text in the sans.
 * @internal Exported for its tests.
 */
export const STYLE_FAMILIES: Record<Exclude<StyleId, "terminal">, { mono: string; sans: string }> = {
  graphite: { mono: "Spline Sans Mono", sans: "Atkinson Hyperlegible Next" },
  redpencil: { mono: "JetBrains Mono", sans: "Instrument Sans" },
  slate: { mono: "IBM Plex Mono", sans: "IBM Plex Sans" },
  studio: { mono: "JetBrains Mono", sans: "Manrope" },
  soft: { mono: "JetBrains Mono", sans: "Plus Jakarta Sans" },
};

/**
 * The families the app draws with for a look: Terminal's font pair, or the
 * style's own faces with the interface in the sans.
 */
export function lookFamilies(style: StyleId, font: string): { mono: string; sans: string } {
  if (style === "terminal") return familiesOf(font);
  const f = STYLE_FAMILIES[style];
  return { mono: f.sans, sans: f.sans };
}

/** The families of a saved pair, Geist for anything unknown. */
export function familiesOf(id: string | null | undefined): { mono: string; sans: string } {
  return FONT_FAMILIES[(id ?? "") as FontPairId] ?? FONT_FAMILIES.geist;
}

/**
 * Geist Mono, the default monospace.
 * @internal Exported for its tests.
 */
export const MONO_FAMILY = FONT_FAMILIES.geist.mono;

/**
 * Geist, the default sans for questions, notes and artifact text.
 * @internal Exported for its tests.
 */
export const SANS_FAMILY = FONT_FAMILIES.geist.sans;
