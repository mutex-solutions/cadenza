import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import * as index from "@cadenza/app-state";
import { PACKAGE, direct, directImports, homes } from "./directImports.js";

const known = homes();
const here = path.join(import.meta.dirname, "../src/app/Any.tsx");
// Every source file of the app (not tests) as text.
const FILES = import.meta.glob(["../src/**/*.{ts,tsx}", "../App.tsx", "../index.ts", "!../src/**/*.test.{ts,tsx}", "!../src/test/**"], {
  query: "?raw",
  import: "default",
  eager: true,
});

it("names the notification exports so the phone leaves out unused tasks, topics and categories", () => {
  const whole = /import\s+\*\s+as\s+\w+\s+from\s+["']expo-notifications["']/;
  expect(Object.keys(FILES).filter((file) => whole.test(FILES[file]))).toEqual([]);
});

describe("imports pointed at the files that hold the names", () => {
  it("give the very same things as the package's index, for every name in it", async () => {
    expect([...known.keys()].sort()).toEqual(Object.keys(index).sort());
    for (const [name, home] of known) {
      const file = await import(/* @vite-ignore */ home.file);
      expect(file[home.name], name).toBe(index[name]);
    }
  });

  it("leave no import of the index in the app's own code, only types, and move no line", () => {
    let changed = 0;
    for (const [file, code] of Object.entries(FILES)) {
      const made = direct(code, path.join(import.meta.dirname, file), known);
      const left = made.split("\n").filter((line) => line.includes(`from "${PACKAGE}"`) && !line.startsWith("import type {"));
      const inType = /^import type \{[^{}]*\} from "@cadenza\/app-state";$/gm;
      expect(left.length, file).toBe([...made.matchAll(inType)].filter(([whole]) => whole.includes("\n")).length);
      expect(made.split("\n").length, file).toBe(code.split("\n").length);
      if (made !== code) changed += 1;
    }
    expect(changed).toBeGreaterThan(100);
  });

  it("keep a name's own name here, leave out types and join names of one file", () => {
    const map = new Map([
      ["one", { file: "/w/state/a.ts", name: "one" }],
      ["two", { file: "/w/state/a.ts", name: "inner" }],
      ["three", { file: "/w/state/b/c.ts", name: "three" }],
    ]);
    const code = `import {\n  one,\n  two as mine,\n  type Kind,\n  three,\n} from "${PACKAGE}";\nuse(one);\n`;
    expect(direct(code, "/w/app/x.ts", map)).toBe(
      'import { one, inner as mine } from "../state/a.ts"; import { three } from "../state/b/c.ts";\n\n\n\n\n\nuse(one);\n',
    );
  });

  it("stay as they are when a name is not in the index", () => {
    const code = `import { nowhere } from "${PACKAGE}";`;
    expect(direct(code, here, known)).toBe(code);
  });

  it("leave a text or a comment alone that shows an import on a line of its own", () => {
    const line = `import { SourcesLibraryStore } from "${PACKAGE}";`;
    const text = `const example = \`\n${line}\n\`;\n/*\n${line}\n*/\n`;
    expect(direct(text, here, known)).toBe(text);
    const both = direct(`${line}\n${text}`, here, known);
    expect(both.startsWith('import { SourcesLibraryStore } from "../')).toBe(true);
    expect(both.endsWith(`\n${text}`)).toBe(true);
  });

  it("make everything new when the index changes: the kept result of a file names where a rule was", () => {
    const config = directImports({ cacheVersion: "1.0" });
    expect(config.cacheVersion).toMatch(/^1\.0:[0-9a-f]{64}$/);
    expect(path.basename(config.transformerPath)).toBe("worker.js");
    expect(readFileSync(config.transformerPath, "utf8")).toContain("homes()");
  });
});
