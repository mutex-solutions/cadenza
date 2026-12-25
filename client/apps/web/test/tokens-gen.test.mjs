// @vitest-environment node
import { readFileSync } from "node:fs";
import { themeCss } from "@cadenza/tokens";
import { expect, it } from "vitest";

// Prettier formats the committed file, so spaces, case and a leading 0 don't count.
const plain = (css) =>
  css
    .toLowerCase()
    .replace(/[\s;]/g, "")
    .replace(/\b0+(\.\d)/g, "$1");

it("tokens.gen.css is what themeCss writes (pnpm gen:tokens)", () => {
  expect(plain(readFileSync(new URL("../src/theme/tokens.gen.css", import.meta.url), "utf8"))).toBe(plain(themeCss()));
});
