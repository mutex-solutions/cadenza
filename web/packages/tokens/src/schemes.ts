/**
 * The ten Terminal colour schemes (ADR-0008), each in light and dark. A
 * scheme sets a few base colours; the rest (lines, tints, surfaces) are mixed
 * from them by mixes.ts, the same way for every scheme.
 */

/** The base colours every scheme sets, in #RRGGBB. */
export interface BaseColors {
  /** Page background. */
  bg: string;
  /** Surfaces on the page: rows, menus, dialogs. */
  sheet: string;
  /** Main text. */
  ink: string;
  /** Secondary text. */
  text2: string;
  /** Quiet text: times, counts, hints. */
  muted: string;
  /** The accent: selection, focus, filled buttons. */
  pencil: string;
  /** The accent as text (links, flags); darker or lighter than pencil to stay readable. */
  pencilText: string;
  good: string;
  bad: string;
  warn: string;
  /** Three extra accents for agent badges and charts. */
  a1: string;
  a2: string;
  a3: string;
}

export interface SchemeMode {
  /** The name shown in the picker for this mode, e.g. "Catppuccin Latte". */
  name: string;
  colors: BaseColors;
}

export interface Scheme {
  id: SchemeId;
  light: SchemeMode;
  dark: SchemeMode;
}

export type SchemeId =
  "cadenza" | "dracula" | "catppuccin" | "tokyonight" | "gruvbox" | "solarized" | "nord" | "onedark" | "github" | "rosepine";

export const DEFAULT_SCHEME: SchemeId = "cadenza";

// Values follow the mock (design/app-web.html); a few accents are a shade
// darker or lighter than the upstream palette so text passes 4.5:1.
export const SCHEMES: readonly Scheme[] = [
  {
    id: "cadenza",
    light: {
      name: "Cadenza",
      colors: {
        bg: "#F4F4F5",
        sheet: "#FFFFFF",
        ink: "#0C0C0E",
        text2: "#45454B",
        muted: "#6A6A72",
        pencil: "#5B3DF5",
        pencilText: "#4C30DB",
        good: "#1B6E3F",
        bad: "#B3261E",
        warn: "#8A5700",
        a1: "#B4530B",
        a2: "#1B6E3F",
        a3: "#2563EB",
      },
    },
    dark: {
      name: "Cadenza",
      colors: {
        bg: "#09090B",
        sheet: "#111114",
        ink: "#E9E9EE",
        text2: "#A6A6B0",
        muted: "#8A8A95",
        pencil: "#A594FF",
        pencilText: "#B6A8FF",
        good: "#59C48B",
        bad: "#F2766E",
        warn: "#E3A84E",
        a1: "#F0A35E",
        a2: "#59C48B",
        a3: "#7DA7FF",
      },
    },
  },
  {
    id: "dracula",
    light: {
      name: "Alucard",
      colors: {
        bg: "#F4EFDA",
        sheet: "#FFFBEB",
        ink: "#1F1F1F",
        text2: "#4A4637",
        muted: "#625C43",
        pencil: "#644AC9",
        pencilText: "#5A40BC",
        good: "#14710A",
        bad: "#B5321F",
        warn: "#77630F",
        a1: "#A34D14",
        a2: "#14710A",
        a3: "#036A96",
      },
    },
    dark: {
      name: "Dracula",
      colors: {
        bg: "#21222C",
        sheet: "#282A36",
        ink: "#F8F8F2",
        text2: "#BFC3D9",
        muted: "#959DC6",
        pencil: "#BD93F9",
        pencilText: "#CDABFB",
        good: "#50FA7B",
        bad: "#FF8282",
        warn: "#F1FA8C",
        a1: "#FFB86C",
        a2: "#50FA7B",
        a3: "#8BE9FD",
      },
    },
  },
  {
    id: "catppuccin",
    light: {
      name: "Catppuccin Latte",
      colors: {
        bg: "#E6E9EF",
        sheet: "#EFF1F5",
        ink: "#4C4F69",
        text2: "#5C5F77",
        muted: "#5F6278",
        pencil: "#8839EF",
        pencilText: "#6A26C4",
        good: "#2A6C1B",
        bad: "#B50D31",
        warn: "#875510",
        a1: "#A84307",
        a2: "#2A6C1B",
        a3: "#1A56CF",
      },
    },
    dark: {
      name: "Catppuccin Mocha",
      colors: {
        bg: "#181825",
        sheet: "#1E1E2E",
        ink: "#CDD6F4",
        text2: "#BAC2DE",
        muted: "#9399B2",
        pencil: "#CBA6F7",
        pencilText: "#CBA6F7",
        good: "#A6E3A1",
        bad: "#F38BA8",
        warn: "#F9E2AF",
        a1: "#FAB387",
        a2: "#A6E3A1",
        a3: "#89B4FA",
      },
    },
  },
  {
    id: "tokyonight",
    light: {
      name: "Tokyo Night Day",
      colors: {
        bg: "#D5D6DB",
        sheet: "#E1E2E7",
        ink: "#343B58",
        text2: "#41486A",
        muted: "#4E567E",
        pencil: "#2B71D4",
        pencilText: "#1D4FA0",
        good: "#435A2C",
        bad: "#A11F3D",
        warn: "#6B5230",
        a1: "#874600",
        a2: "#435A2C",
        a3: "#7234C9",
      },
    },
    dark: {
      name: "Tokyo Night",
      colors: {
        bg: "#16161E",
        sheet: "#1A1B26",
        ink: "#C0CAF5",
        text2: "#A9B1D6",
        muted: "#8089B5",
        pencil: "#7AA2F7",
        pencilText: "#8DB0FA",
        good: "#9ECE6A",
        bad: "#F7768E",
        warn: "#E0AF68",
        a1: "#FF9E64",
        a2: "#9ECE6A",
        a3: "#BB9AF7",
      },
    },
  },
  {
    id: "gruvbox",
    light: {
      name: "Gruvbox Light",
      colors: {
        bg: "#F2E5BC",
        sheet: "#FBF1C7",
        ink: "#3C3836",
        text2: "#504945",
        muted: "#5E554E",
        pencil: "#AF3A03",
        pencilText: "#9A3303",
        good: "#5F5B0B",
        bad: "#9D0006",
        warn: "#7F530E",
        a1: "#9A3303",
        a2: "#5F5B0B",
        a3: "#076678",
      },
    },
    dark: {
      name: "Gruvbox Dark",
      colors: {
        bg: "#1D2021",
        sheet: "#282828",
        ink: "#EBDBB2",
        text2: "#D5C4A1",
        muted: "#A89984",
        pencil: "#FE8019",
        pencilText: "#FE8019",
        good: "#B8BB26",
        bad: "#FB8072",
        warn: "#FABD2F",
        a1: "#FE8019",
        a2: "#B8BB26",
        a3: "#83A598",
      },
    },
  },
  {
    id: "solarized",
    light: {
      name: "Solarized Light",
      colors: {
        bg: "#EEE8D5",
        sheet: "#FDF6E3",
        ink: "#073642",
        text2: "#4C5F65",
        muted: "#4C5F65",
        pencil: "#1F75B3",
        pencilText: "#18649A",
        good: "#505D00",
        bad: "#B32522",
        warn: "#715500",
        a1: "#A63C10",
        a2: "#505D00",
        a3: "#186962",
      },
    },
    dark: {
      name: "Solarized Dark",
      colors: {
        bg: "#00212B",
        sheet: "#002B36",
        ink: "#96A4A4",
        text2: "#93A2A4",
        muted: "#869A9F",
        pencil: "#268BD2",
        pencilText: "#50A6E4",
        good: "#99AB2B",
        bad: "#EB7F7D",
        warn: "#C19C2B",
        a1: "#DC7041",
        a2: "#859900",
        a3: "#2AA198",
      },
    },
  },
  {
    id: "nord",
    light: {
      name: "Nord Light",
      colors: {
        bg: "#E5E9F0",
        sheet: "#ECEFF4",
        ink: "#2E3440",
        text2: "#3B4252",
        muted: "#4C566A",
        pencil: "#4C6A92",
        pencilText: "#3F5D85",
        good: "#436832",
        bad: "#9A3D46",
        warn: "#755A1A",
        a1: "#9A4C32",
        a2: "#436832",
        a3: "#7A5274",
      },
    },
    dark: {
      name: "Nord",
      colors: {
        bg: "#242933",
        sheet: "#2E3440",
        ink: "#ECEFF4",
        text2: "#D8DEE9",
        muted: "#A3ADC0",
        pencil: "#88C0D0",
        pencilText: "#88C0D0",
        good: "#A3BE8C",
        bad: "#E5A5AD",
        warn: "#EBCB8B",
        a1: "#D99A86",
        a2: "#A3BE8C",
        a3: "#C4A2BE",
      },
    },
  },
  {
    id: "onedark",
    light: {
      name: "One Light",
      colors: {
        bg: "#F0F0F1",
        sheet: "#FAFAFA",
        ink: "#383A42",
        text2: "#4F525D",
        muted: "#5E616B",
        pencil: "#3A6EDD",
        pencilText: "#2D5BC2",
        good: "#337232",
        bad: "#B0382B",
        warn: "#7F5701",
        a1: "#7F5701",
        a2: "#337232",
        a3: "#8E208C",
      },
    },
    dark: {
      name: "One Dark",
      colors: {
        bg: "#21252B",
        sheet: "#282C34",
        ink: "#DCDFE4",
        text2: "#ABB2BF",
        muted: "#959CA8",
        pencil: "#61AFEF",
        pencilText: "#66B1EF",
        good: "#98C379",
        bad: "#EA8F96",
        warn: "#E5C07B",
        a1: "#D19A66",
        a2: "#98C379",
        a3: "#CB8BE2",
      },
    },
  },
  {
    id: "github",
    light: {
      name: "GitHub Light",
      colors: {
        bg: "#F6F8FA",
        sheet: "#FFFFFF",
        ink: "#1F2328",
        text2: "#424A53",
        muted: "#59636E",
        pencil: "#0969DA",
        pencilText: "#0860C4",
        good: "#187733",
        bad: "#C0202A",
        warn: "#875A00",
        a1: "#A84400",
        a2: "#1A7F37",
        a3: "#7444CC",
      },
    },
    dark: {
      name: "GitHub Dark",
      colors: {
        bg: "#010409",
        sheet: "#0D1117",
        ink: "#E6EDF3",
        text2: "#C9D1D9",
        muted: "#8D96A0",
        pencil: "#4493F8",
        pencilText: "#58A6FF",
        good: "#3FB950",
        bad: "#F85149",
        warn: "#D29922",
        a1: "#DB6D28",
        a2: "#3FB950",
        a3: "#A371F7",
      },
    },
  },
  {
    id: "rosepine",
    light: {
      name: "Rosé Pine Dawn",
      colors: {
        bg: "#F2E9E1",
        sheet: "#FFFAF3",
        ink: "#575279",
        text2: "#5F5A84",
        muted: "#5F5B78",
        pencil: "#A2546B",
        pencilText: "#8E4554",
        good: "#235C73",
        bad: "#A13B46",
        warn: "#875516",
        a1: "#875516",
        a2: "#235C73",
        a3: "#76618F",
      },
    },
    dark: {
      name: "Rosé Pine",
      colors: {
        bg: "#191724",
        sheet: "#1F1D2E",
        ink: "#E0DEF4",
        text2: "#C9C6E0",
        muted: "#9F9BB8",
        pencil: "#EBBCBA",
        pencilText: "#EBBCBA",
        good: "#9CCFD8",
        bad: "#EB6F92",
        warn: "#F6C177",
        a1: "#F6C177",
        a2: "#9CCFD8",
        a3: "#C4A7E7",
      },
    },
  },
];

/** The scheme with this id, or the default for an unknown one (e.g. an old saved value). */
export function schemeById(id: string | null | undefined): Scheme {
  return SCHEMES.find((s) => s.id === id) ?? (SCHEMES[0] as Scheme);
}
