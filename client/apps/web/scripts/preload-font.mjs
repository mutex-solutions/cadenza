// A Vite plugin for the web build: starts loading the default look's main font (Geist Mono, Latin) with the page,
// not once the first text is laid out. One font only (client/size-budgets.json); the others load when used.

const FONT = /geist-mono-latin-wght-normal-[\w-]+\.woff2$/;

export function preloadFont() {
  return {
    name: "preload-font",
    apply: "build",
    transformIndexHtml: {
      order: "post",
      handler(_html, ctx) {
        const file = Object.keys(ctx.bundle ?? {}).find((f) => FONT.test(f));
        if (!file) throw new Error("preload-font: the build has no Geist Mono file; update the name in scripts/preload-font.mjs");
        // Browsers fetch fonts without credentials, so a preload without crossorigin would load it twice.
        const attrs = { rel: "preload", as: "font", type: "font/woff2", crossorigin: true, href: `/${file}` };
        return [{ tag: "link", attrs, injectTo: "head" }];
      },
    },
  };
}
