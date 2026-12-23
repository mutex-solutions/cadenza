// A PostCSS plugin for the web build: drops the WOFF source of a font face that also has a WOFF2 one, so the
// build doesn't emit (and the server doesn't embed) font copies that no supported browser downloads.

/** @returns {import("postcss").Plugin} */
export function woff2Only() {
  return {
    postcssPlugin: "woff2-only",
    Declaration: {
      src(decl) {
        if (/format\((["']?)woff2\1\)/.test(decl.value)) decl.value = decl.value.replace(/,\s*url\([^)]*\)\s*format\((["']?)woff\1\)/g, "");
      },
    },
  };
}
