/**
 * The app's fonts: a monospace for the app and a sans for long reading, the
 * pair picked under Settings → Font (ADR-0008; the mock's TFONTS). Geist is
 * the default. The expo-font config plugin in app.json embeds each pair's
 * 400, 500, 600 and 700 weights at build time under these family names on
 * iOS and Android alike.
 */
import type { FontPairId } from "@cadenza/tokens";

/** Each pair's family names, as the bundled files name themselves. */
export const FONT_FAMILIES: Record<FontPairId, { mono: string; sans: string }> = {
  geist: { mono: "Geist Mono", sans: "Geist" },
  plex: { mono: "IBM Plex Mono", sans: "IBM Plex Sans" },
  jetbrains: { mono: "JetBrains Mono", sans: "JetBrains Mono" },
  fira: { mono: "Fira Code", sans: "Fira Sans" },
};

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
