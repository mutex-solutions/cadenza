/**
 * @packageDocumentation
 * The design tokens both apps draw from: colour schemes, font pairs, the theme
 * CSS built from them, and the saved look (scheme, fonts, appearance).
 */
export { SCHEMES, type SchemeId } from "./schemes.ts";
export { FONT_PAIRS } from "./fonts.ts";
export { THEME_ATTRS, themeCss } from "./css.ts";
export { APPEARANCES, type Appearance, modeOf, readLook, type Look } from "./look.ts";
export { DEFAULT_STYLE, STYLES, TEXT_SIZES, styleById, type Style, type StyleId } from "./styles.ts";
