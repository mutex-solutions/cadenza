// @vitest-environment node
// Check the installed editor: its locale imports are generated and may change with an upgrade.
import { readFileSync } from "node:fs";
import { expect, it } from "vitest";
import { drawingAssets } from "./drawing-assets.mjs";

it("bundles only the drawing editor's default language", () => {
  const file = new URL("../node_modules/@excalidraw/excalidraw/dist/prod/index.js", import.meta.url);
  const source = readFileSync(file, "utf8");
  const code = drawingAssets().transform(source, file.pathname) ?? source;
  const locales = [...code.matchAll(/import\("\.\/locales\/([\w-]+)\.js"\)/g)].map((m) => m[1]);
  expect(locales).toHaveLength(1);
  expect(locales[0]).toMatch(/^en-[A-Z0-9]{8}$/);
});
