import { fallbackFamilies, type FaceName } from "./fallbacks.ts";
import type { FontPairId } from "./ids.ts";

/** The four font pairs: a monospace for the app and a sans for long text inside artifacts. */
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

const MONO_FALLBACK = "ui-monospace, SFMono-Regular, Consolas, monospace";
const SANS_FALLBACK = "system-ui, -apple-system, Segoe UI, sans-serif";

const mono = (family: string, face: FaceName) => `"${family}", ${fallbackFamilies(face)}, ${MONO_FALLBACK}`;
const sans = (family: string, face: FaceName) => `"${family}", ${fallbackFamilies(face)}, ${SANS_FALLBACK}`;

export const FONT_PAIRS: readonly FontPair[] = [
  {
    id: "geist",
    name: "Geist Mono + Geist",
    note: "Recommended. Made as a pair: mono for the app, sans for long reading.",
    mono: mono("Geist Mono Variable", "Geist Mono"),
    prose: sans("Geist Variable", "Geist"),
  },
  {
    id: "plex",
    name: "IBM Plex Mono + Sans",
    note: "Also a true pair. A bit warmer and more technical.",
    mono: mono("IBM Plex Mono", "IBM Plex Mono"),
    prose: sans("IBM Plex Sans Variable", "IBM Plex Sans"),
  },
  {
    id: "jetbrains",
    name: "JetBrains Mono only",
    note: "Mono everywhere, even long text. Most like a real terminal.",
    mono: mono("JetBrains Mono Variable", "JetBrains Mono"),
    prose: mono("JetBrains Mono Variable", "JetBrains Mono"),
  },
  {
    id: "fira",
    name: "Fira Code + Fira Sans",
    note: "Mozilla's pair. Narrow and friendly.",
    mono: mono("Fira Code Variable", "Fira Code"),
    prose: sans("Fira Sans", "Fira Sans"),
  },
];
