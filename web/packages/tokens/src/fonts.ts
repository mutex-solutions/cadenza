/**
 * The four font pairs (ADR-0008): a monospace for the app and a sans for long
 * text inside artifacts. Cadenza serves the font files itself; the app's
 * stylesheet declares them, and a browser downloads only the pair in use.
 */
export interface FontPair {
  id: FontPairId;
  /** The name in the picker. */
  name: string;
  /** One line under the name. */
  note: string;
  /** CSS font-family of the app (monospace). */
  mono: string;
  /** CSS font-family of long text. */
  prose: string;
}

export type FontPairId = "geist" | "plex" | "jetbrains" | "fira";

export const DEFAULT_FONT_PAIR: FontPairId = "geist";

const MONO_FALLBACK = "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace";
const SANS_FALLBACK = "system-ui, -apple-system, Segoe UI, sans-serif";

export const FONT_PAIRS: readonly FontPair[] = [
  {
    id: "geist",
    name: "Geist Mono + Geist",
    note: "Recommended. Made as a pair: mono for the app, sans for long reading.",
    mono: `"Geist Mono Variable", ${MONO_FALLBACK}`,
    prose: `"Geist Variable", ${SANS_FALLBACK}`,
  },
  {
    id: "plex",
    name: "IBM Plex Mono + Sans",
    note: "Also a true pair. A bit warmer and more technical.",
    mono: `"IBM Plex Mono", ${MONO_FALLBACK}`,
    prose: `"IBM Plex Sans Variable", ${SANS_FALLBACK}`,
  },
  {
    id: "jetbrains",
    name: "JetBrains Mono only",
    note: "Mono everywhere, even long text. Most like a real terminal.",
    mono: `"JetBrains Mono Variable", ${MONO_FALLBACK}`,
    prose: `"JetBrains Mono Variable", ${MONO_FALLBACK}`,
  },
  {
    id: "fira",
    name: "Fira Code + Fira Sans",
    note: "Mozilla's pair. Narrow and friendly.",
    mono: `"Fira Code Variable", ${MONO_FALLBACK}`,
    prose: `"Fira Sans", ${SANS_FALLBACK}`,
  },
];

/** The pair with this id, or the default for an unknown one. */
export function fontPairById(id: string | null | undefined): FontPair {
  return FONT_PAIRS.find((f) => f.id === id) ?? (FONT_PAIRS[0] as FontPair);
}
