/**
 * The Style picker's six whole-app looks. Terminal also takes a colour scheme (schemes.ts) and a font pair
 * (fonts.ts); the others carry their own colours and fonts.
 */
import { fallbackFamilies } from "./fallbacks.ts";
import { DEFAULT_STYLE, type StyleId } from "./ids.ts";

/** The base colours a style sets, in #RRGGBB (rgba for glass). */
interface StyleColors {
  bg: string;
  sheet: string;
  sheet2: string;
  sheet3: string;
  line: string;
  lineStrong: string;
  ink: string;
  text2: string;
  muted: string;
  staff: string;
  pencil: string;
  pencilText: string;
  pencilSoft: string;
  glass: string;
}

interface StyleFonts {
  /** CSS font-family of the interface. */
  sans: string;
  /** CSS font-family of italics and the tempo line. */
  ital: string;
  /** CSS font-family of code, ids and numbers. */
  mono: string;
}

export interface Style {
  id: StyleId;
  /** The name in the picker. */
  name: string;
  /** The four swatches in the picker: background, ink, accent, dark background. */
  swatches: readonly [string, string, string, string];
  light: StyleColors;
  dark: StyleColors;
  fonts: StyleFonts;
  /** Corner radius of grouped lists, in rem. */
  groupRadius: number;
  /** True when the colour scheme and font pair pickers apply (Terminal only). */
  takesScheme: boolean;
}

const SANS = "system-ui, -apple-system, sans-serif";
// The web app serves every face (Fontsource variable WOFF2, named "<face> Variable"); the plain name comes first for
// devices that have the face installed.
const MONO = "ui-monospace, monospace";

export const STYLES: readonly Style[] = [
  {
    id: "graphite",
    name: "Graphite",
    swatches: ["#F1F1F1", "#171717", "#1F62D6", "#0F0F0F"],
    light: {
      bg: "#F1F1F1",
      sheet: "#FFFFFF",
      sheet2: "#F6F6F6",
      sheet3: "#EBEBEB",
      line: "#E4E4E4",
      lineStrong: "#CACACA",
      ink: "#171717",
      text2: "#4D4D4D",
      muted: "#6B6B6B",
      staff: "#D2D2D2",
      pencil: "#1F62D6",
      pencilText: "#1A55BC",
      pencilSoft: "#EAF0FC",
      glass: "rgba(241,241,241,.82)",
    },
    dark: {
      bg: "#0F0F0F",
      sheet: "#191919",
      sheet2: "#202020",
      sheet3: "#2A2A2A",
      line: "#2A2A2A",
      lineStrong: "#3D3D3D",
      ink: "#EEEEEE",
      text2: "#ADADAD",
      muted: "#8C8C8C",
      staff: "#363636",
      pencil: "#6E9FFF",
      pencilText: "#8DB3FF",
      pencilSoft: "#16213A",
      glass: "rgba(15,15,15,.78)",
    },
    fonts: {
      sans: `"Atkinson Hyperlegible Next", "Atkinson Hyperlegible Next Variable", ${fallbackFamilies("Atkinson Hyperlegible Next")}, ${SANS}`,
      ital: `"Literata", "Literata Variable", ${fallbackFamilies("Literata")}, Georgia, serif`,
      mono: `"Spline Sans Mono", "Spline Sans Mono Variable", ${fallbackFamilies("Spline Sans Mono")}, ${MONO}`,
    },
    groupRadius: 1,
    takesScheme: false,
  },
  {
    id: "redpencil",
    name: "Red Pencil",
    swatches: ["#F3F3F1", "#1A1A19", "#C62F24", "#121211"],
    light: {
      bg: "#F3F3F1",
      sheet: "#FFFFFF",
      sheet2: "#F7F7F5",
      sheet3: "#ECECE9",
      line: "#E2E2DE",
      lineStrong: "#C9C9C4",
      ink: "#1A1A19",
      text2: "#4B4B48",
      muted: "#6C6C68",
      staff: "#D6D6D1",
      pencil: "#C62F24",
      pencilText: "#B0281E",
      pencilSoft: "#FBEAE7",
      glass: "rgba(243,243,241,.84)",
    },
    dark: {
      bg: "#121211",
      sheet: "#1B1B1A",
      sheet2: "#222221",
      sheet3: "#2B2B29",
      line: "#2B2B29",
      lineStrong: "#3E3E3B",
      ink: "#EDEDEA",
      text2: "#ADADA8",
      muted: "#8C8C87",
      staff: "#363634",
      pencil: "#FF6B5C",
      pencilText: "#FF8576",
      pencilSoft: "#331A17",
      glass: "rgba(18,18,17,.8)",
    },
    fonts: {
      sans: `"Instrument Sans", "Instrument Sans Variable", ${fallbackFamilies("Instrument Sans")}, ${SANS}`,
      ital: `"Instrument Serif", ${fallbackFamilies("Instrument Serif")}, Georgia, serif`,
      mono: `"JetBrains Mono", "JetBrains Mono Variable", ${fallbackFamilies("JetBrains Mono")}, ${MONO}`,
    },
    groupRadius: 0,
    takesScheme: false,
  },
  {
    id: "slate",
    name: "Slate",
    swatches: ["#ECEFF3", "#13202C", "#0A7C70", "#0D131A"],
    light: {
      bg: "#ECEFF3",
      sheet: "#FFFFFF",
      sheet2: "#F4F6F9",
      sheet3: "#E3E8EE",
      line: "#DCE2E9",
      lineStrong: "#C2CBD6",
      ink: "#13202C",
      text2: "#435263",
      muted: "#617082",
      staff: "#CDD5DF",
      pencil: "#0A7C70",
      pencilText: "#086A60",
      pencilSoft: "#DEF2EF",
      glass: "rgba(236,239,243,.84)",
    },
    dark: {
      bg: "#0D131A",
      sheet: "#141C25",
      sheet2: "#19232E",
      sheet3: "#212C39",
      line: "#222D3A",
      lineStrong: "#33414F",
      ink: "#E6ECF2",
      text2: "#A3B0BE",
      muted: "#7F8D9C",
      staff: "#2A3644",
      pencil: "#3CC7B2",
      pencilText: "#5ED6C3",
      pencilSoft: "#10302C",
      glass: "rgba(13,19,26,.8)",
    },
    fonts: {
      sans: `"IBM Plex Sans", "IBM Plex Sans Variable", ${fallbackFamilies("IBM Plex Sans")}, ${SANS}`,
      ital: `"IBM Plex Sans", "IBM Plex Sans Variable", ${fallbackFamilies("IBM Plex Sans")}, ${SANS}`,
      mono: `"IBM Plex Mono", ${fallbackFamilies("IBM Plex Mono")}, ${MONO}`,
    },
    groupRadius: 0.625,
    takesScheme: false,
  },
  {
    id: "studio",
    name: "Studio",
    swatches: ["#EEECE8", "#1F1B17", "#A85F00", "#13110F"],
    light: {
      bg: "#EEECE8",
      sheet: "#FBFAF8",
      sheet2: "#F4F2EE",
      sheet3: "#E7E4DE",
      line: "#E0DCD5",
      lineStrong: "#C8C2B8",
      ink: "#1F1B17",
      text2: "#4E473F",
      muted: "#71695F",
      staff: "#D5CFC6",
      pencil: "#A85F00",
      pencilText: "#955400",
      pencilSoft: "#FAEED9",
      glass: "rgba(238,236,232,.84)",
    },
    dark: {
      bg: "#13110F",
      sheet: "#1C1916",
      sheet2: "#23201C",
      sheet3: "#2C2823",
      line: "#2C2823",
      lineStrong: "#40392F",
      ink: "#F1ECE4",
      text2: "#B5AC9F",
      muted: "#8F877B",
      staff: "#3A342C",
      pencil: "#F2A33A",
      pencilText: "#F6B55C",
      pencilSoft: "#33240F",
      glass: "rgba(19,17,15,.8)",
    },
    fonts: {
      sans: `"Manrope", "Manrope Variable", ${fallbackFamilies("Manrope")}, ${SANS}`,
      ital: `"Manrope", "Manrope Variable", ${fallbackFamilies("Manrope")}, ${SANS}`,
      mono: `"JetBrains Mono", "JetBrains Mono Variable", ${fallbackFamilies("JetBrains Mono")}, ${MONO}`,
    },
    groupRadius: 1.125,
    takesScheme: false,
  },
  {
    id: "terminal",
    name: "Terminal",
    swatches: ["#F4F4F5", "#0C0C0E", "#5B3DF5", "#09090B"],
    light: {
      bg: "#F4F4F5",
      sheet: "#FFFFFF",
      sheet2: "#F8F8F9",
      sheet3: "#EDEDEF",
      line: "#DEDEE2",
      lineStrong: "#C4C4CA",
      ink: "#0C0C0E",
      text2: "#45454B",
      muted: "#6A6A72",
      staff: "#D4D4D9",
      pencil: "#5B3DF5",
      pencilText: "#4C30DB",
      pencilSoft: "#EEEAFE",
      glass: "rgba(244,244,245,.86)",
    },
    dark: {
      bg: "#09090B",
      sheet: "#111114",
      sheet2: "#17171B",
      sheet3: "#1F1F24",
      line: "#222228",
      lineStrong: "#34343C",
      ink: "#E9E9EE",
      text2: "#A6A6B0",
      muted: "#7E7E89",
      staff: "#2A2A31",
      pencil: "#A594FF",
      pencilText: "#B6A8FF",
      pencilSoft: "#1E1838",
      glass: "rgba(9,9,11,.82)",
    },
    fonts: {
      sans: `"JetBrains Mono", "JetBrains Mono Variable", ${fallbackFamilies("JetBrains Mono")}, ${MONO}`,
      ital: `"JetBrains Mono", "JetBrains Mono Variable", ${fallbackFamilies("JetBrains Mono")}, ${MONO}`,
      mono: `"JetBrains Mono", "JetBrains Mono Variable", ${fallbackFamilies("JetBrains Mono")}, ${MONO}`,
    },
    groupRadius: 0.25,
    takesScheme: true,
  },
  {
    id: "soft",
    name: "Soft",
    swatches: ["#F1F0F6", "#1A1730", "#5848E0", "#100F18"],
    light: {
      bg: "#F1F0F6",
      sheet: "#FFFFFF",
      sheet2: "#F6F5FA",
      sheet3: "#EAE8F2",
      line: "#E5E2EF",
      lineStrong: "#CBC7DA",
      ink: "#1A1730",
      text2: "#4A4662",
      muted: "#6C6884",
      staff: "#D7D3E4",
      pencil: "#5848E0",
      pencilText: "#4B3CCB",
      pencilSoft: "#ECE9FD",
      glass: "rgba(241,240,246,.84)",
    },
    dark: {
      bg: "#100F18",
      sheet: "#191724",
      sheet2: "#1F1D2C",
      sheet3: "#282535",
      line: "#272436",
      lineStrong: "#3A364D",
      ink: "#EEECF7",
      text2: "#ACA8C2",
      muted: "#8985A0",
      staff: "#322E44",
      pencil: "#9C90FF",
      pencilText: "#B0A6FF",
      pencilSoft: "#221E40",
      glass: "rgba(16,15,24,.8)",
    },
    fonts: {
      sans: `"Plus Jakarta Sans", "Plus Jakarta Sans Variable", ${fallbackFamilies("Plus Jakarta Sans")}, ${SANS}`,
      ital: `"Plus Jakarta Sans", "Plus Jakarta Sans Variable", ${fallbackFamilies("Plus Jakarta Sans")}, ${SANS}`,
      mono: `"JetBrains Mono", "JetBrains Mono Variable", ${fallbackFamilies("JetBrains Mono")}, ${MONO}`,
    },
    groupRadius: 1.375,
    takesScheme: false,
  },
];

/** The style with this id, or the default for an unknown one. */
export function styleById(id: string | null | undefined): Style {
  return STYLES.find((s) => s.id === id) ?? (STYLES.find((s) => s.id === DEFAULT_STYLE) as Style);
}

export type TextSize = "s" | "m" | "l";

/** The root font-size scales of Settings → Text size. */
export const TEXT_SIZES: readonly { id: TextSize; name: string; scale: number }[] = [
  { id: "s", name: "Small", scale: 0.875 },
  { id: "m", name: "Default", scale: 1 },
  { id: "l", name: "Large", scale: 1.125 },
];
