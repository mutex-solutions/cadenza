/**
 * The names of the styles, schemes and font pairs, apart from their colours and fonts: the web app reads the saved
 * look at startup and needs only these, as the stylesheet has the rest.
 */
export const STYLE_IDS = ["graphite", "redpencil", "slate", "studio", "terminal", "soft"] as const;
export const SCHEME_IDS = [
  "cadenza",
  "dracula",
  "catppuccin",
  "tokyonight",
  "gruvbox",
  "solarized",
  "nord",
  "onedark",
  "github",
  "rosepine",
] as const;
export const FONT_PAIR_IDS = ["geist", "plex", "jetbrains", "fira"] as const;

export type StyleId = (typeof STYLE_IDS)[number];
export type SchemeId = (typeof SCHEME_IDS)[number];
export type FontPairId = (typeof FONT_PAIR_IDS)[number];

export const DEFAULT_STYLE: StyleId = "terminal";
export const DEFAULT_SCHEME: SchemeId = "cadenza";
export const DEFAULT_FONT_PAIR: FontPairId = "geist";
