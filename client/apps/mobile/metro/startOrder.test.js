import { readFileSync } from "node:fs";
import path from "node:path";
import { expect, it } from "vitest";

it("asks the phone for the sources before the app's own code is loaded", () => {
  const code = readFileSync(path.join(import.meta.dirname, "../index.ts"), "utf8");
  const imported = [...code.matchAll(/^import (?:.* from )?"(.+)";$/gm)].map(([, from]) => from);
  expect(imported.slice(0, 3)).toEqual(["expo", "./src/app/readAhead", "./App"]);
});
