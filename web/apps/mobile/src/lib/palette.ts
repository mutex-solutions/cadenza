/**
 * The Terminal style's Cadenza scheme, light and dark (plan §5.5, the mock's
 * `[data-skin="terminal"]`). The other nine schemes and the font pairs come
 * from the shared token package (ADR-0008) when it lands; screens only ever
 * read these names.
 */
export interface Colors {
  bg: string;
  /** Cards, sheets and the search box. */
  sheet: string;
  /** Pressed rows and quiet fills. */
  surface: string;
  line: string;
  lineStrong: string;
  text: string;
  text2: string;
  muted: string;
  /** The accent ("pencil"): needs-you marks, links, selected options. */
  accent: string;
  /** Text on an accent background. */
  accentText: string;
  /** Accent-coloured text on the page. */
  accentInk: string;
  /** Tinted request cards. */
  accentSoft: string;
  danger: string;
  dangerSoft: string;
  good: string;
  scrim: string;
}

const light: Colors = {
  bg: "#F4F4F5",
  sheet: "#FFFFFF",
  surface: "#EDEDEF",
  line: "#DEDEE2",
  lineStrong: "#C4C4CA",
  text: "#0C0C0E",
  text2: "#45454B",
  muted: "#6A6A72",
  accent: "#5B3DF5",
  accentText: "#FFFFFF",
  accentInk: "#4C30DB",
  accentSoft: "#EEEAFE",
  danger: "#B3261E",
  dangerSoft: "#FBE7E5",
  good: "#1B6E3F",
  scrim: "rgba(10,10,10,0.32)",
};

const dark: Colors = {
  bg: "#09090B",
  sheet: "#111114",
  surface: "#1F1F24",
  line: "#222228",
  lineStrong: "#34343C",
  text: "#E9E9EE",
  text2: "#A6A6B0",
  muted: "#7E7E89",
  accent: "#A594FF",
  accentText: "#09090B",
  accentInk: "#B6A8FF",
  accentSoft: "#1E1838",
  danger: "#F2766E",
  dangerSoft: "#2F1614",
  good: "#59C48B",
  scrim: "rgba(0,0,0,0.55)",
};

/** Appearance: follow the phone, or always light or dark (Theme sheet, Settings → Style). */
export type Appearance = "auto" | "light" | "dark";

export const APPEARANCES: readonly { value: Appearance; label: string }[] = [
  { value: "auto", label: "Auto" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
];

/** The colours for an appearance and the phone's own scheme. */
export function colorsFor(
  appearance: Appearance,
  system: "light" | "dark" | null | undefined,
): { colors: Colors; scheme: "light" | "dark" } {
  const scheme = appearance === "auto" ? (system === "dark" ? "dark" : "light") : appearance;
  return { colors: scheme === "dark" ? dark : light, scheme };
}
