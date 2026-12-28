// Diagrams and formulas are drawn by one version each: a second one is a weakness to repair twice.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

const lock = readFileSync(join(import.meta.dirname, "../../../pnpm-lock.yaml"), "utf8");

it.each(["katex", "mermaid"])("one version of %s is installed", (name) => {
  const versions = [...lock.matchAll(new RegExp(`^  ${name}@([\\d.]+)[(:]`, "gm"))].map((m) => m[1]);
  expect(new Set(versions).size, versions.join(", ")).toBe(1);
});
