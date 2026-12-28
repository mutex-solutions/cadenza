// Patterns with large tables of Unicode's letters: made when a function needs them, and finding the same as before.
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";
import { runInNewContext } from "node:vm";
import { describe, expect, it } from "vitest";
import { latePatterns } from "./latePatterns.js";

const app = path.join(import.meta.dirname, "..");
const late = (code, file = "/app/a.js") => latePatterns(file, Buffer.from(code)).toString("utf8");
/** Runs both forms of the same code on a text and gives what each found. */
const both = (code, ...args) => [code, late(code)].map((c) => runInNewContext(`${c}\n;f`)(...args));

describe("a pattern with a class of Unicode's letters", () => {
  it("leaves no table in a function's code, and keeps the lines where they were", () => {
    const code = "function f(s) {\n  return /[\\p{L}\\p{N}]/u.test(s);\n}\nf('a');";
    const made = late(code);
    expect(made).toContain('new RegExp("[\\\\p{L}\\\\p{N}]", "u")');
    expect(made).not.toMatch(/\/\[\\p/);
    expect(made.split("\n").indexOf("f('a');")).toBe(3);
  });

  it("is made once, not at each use", () => {
    let count = 0;
    const world = {
      RegExp: function (...args) {
        count++;
        return new RegExp(...args);
      },
    };
    const f = runInNewContext(`${late("function f(s) { return /\\p{L}/u.test(s); }")}\n;f`, world);
    expect(count).toBe(0);
    expect([f("é"), f("1"), f("ж")]).toEqual([true, false, true]);
    expect(count).toBe(1);
  });

  it.each([
    ["a flag g that remembers where it was", "function f(s) { const once = () => /\\p{L}/gu.test(s); return [once(), once(), once()]; }"],
    ["match and replace", "function f(s) { return [s.match(/\\p{L}+/gu), s.replace(/\\p{M}/gu, ''), s.replace(/(\\p{L})/gu, '<$1>')]; }"],
    ["quotes, slashes and backslashes in it", "function f(s) { return s.split(/[\"'\\/\\\\]|\\p{P}/u); }"],
    ["two in one line", "const f = (s) => /\\p{Lu}/u.test(s) || /^\\p{N}/u.exec(s);"],
  ])("finds the same with %s", (_, code) => {
    for (const text of ["", "a", "Trần 5", "1/2\\3\"x'y", "日本 – ж"]) {
      const [before, after] = both(code, text);
      expect(JSON.stringify(after)).toBe(JSON.stringify(before));
    }
  });

  it("gives the same text for .source, without a pattern", () => {
    const code = 'const t = /(?=[`\\/"])[\\p{P}\\p{S}]/u.source; const f = () => t;';
    const [before, after] = both(code);
    expect(after).toBe(before);
    expect(late(code)).not.toContain("RegExp");
  });

  it("stays outside of functions, where it would be made as the app starts", () => {
    const code = "const L = /\\p{L}/u;\nclass A { static p = /\\p{N}/u; }";
    expect(late(code)).toBe(code);
  });

  it("is left alone where there is none, and in a file that isn't code", () => {
    const code = Buffer.from("const a = /[a-z]/;");
    expect(latePatterns("/app/a.js", code)).toBe(code);
    const text = Buffer.from("\\p{L}");
    expect(latePatterns("/app/a.txt", text)).toBe(text);
  });
});

it("finds no such pattern left in our own code", () => {
  const load = createRequire(path.join(app, "package.json"));
  for (const root of [path.join(app, "src"), path.join(path.dirname(load.resolve("@cadenza/app-state")), ".")]) {
    for (const f of readdirSync(root, { recursive: true }).filter((f) => /\.tsx?$/.test(f) && !/\.test\.tsx?$/.test(f))) {
      const code = latePatterns(f, readFileSync(path.join(root, f))).toString("utf8");
      expect(code.match(/\/[^/\n]*\\p\{[^\n]*\/[gimsuy]+\b/g)?.filter((m) => !m.includes("RegExp")) ?? [], f).toEqual([]);
    }
  }
});
