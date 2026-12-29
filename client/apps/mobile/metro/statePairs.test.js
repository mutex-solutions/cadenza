// React's pairs read by their place: the same values as before, and only where React gives an array of its own.
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { runInNewContext } from "node:vm";
import { describe, expect, it } from "vitest";
import { statePairs } from "./statePairs.js";

const app = path.join(import.meta.dirname, "..");
const pairs = (code, file = "/app/a.ts") => statePairs(file, Buffer.from(code)).toString("utf8");
const REACT = 'import { useState, useReducer as reduce, useTransition } from "react";\n';
/** Runs a body with hooks that give arrays like React's, and says what is asked of them. */
function run(code) {
  const asked = [];
  const hook = (first) => (asked.push(first), [first, `set ${first}`]);
  const result = runInNewContext(`${code.replace(/^import .*\n/, "")}\n;f()`, { useState: hook, reduce: hook, useTransition: hook });
  return { result: JSON.stringify(result), asked };
}

describe("a pair that React gives", () => {
  it.each([
    ["both parts", "const [a, setA] = useState(1); return [a, setA];"],
    ["one part", "const [a] = useState(1); return a;"],
    ["only the second part", "const [, setA] = reduce(1); return setA;"],
    ["none", "const [] = useTransition(1); return 0;"],
    ["several in one statement", "let [a, setA] = useState(1), b = a + 1, [c] = useState(b); a = 5; return [a, setA, b, c];"],
    ["one inside another's first value", "const [a] = useState((() => { const [b] = useState(2); return b; })()); return a;"],
    ["a name like the one it makes", "const _pair0 = 7; const [a] = useState(1); return [_pair0, a];"],
  ])("means the same with %s", (_, body) => {
    const code = `${REACT}function f() { ${body} }`;
    expect(pairs(code)).not.toMatch(/\] = (useState|reduce|useTransition)/);
    expect(run(pairs(code))).toEqual(run(code));
  });

  it("keeps every line where it was", () => {
    const code = `${REACT}const [\n  a,\n  setA,\n] = useState<string | null>(\n  null,\n);\nlast();`;
    const made = pairs(code);
    expect(made).toContain("useState<string | null>(\n  null,\n), a = _pair0[0], setA = _pair0[1];");
    expect(made.split("\n").indexOf("last();")).toBe(code.split("\n").indexOf("last();"));
  });
});

it.each([
  ["a hook of the same name from elsewhere", 'import { useState } from "./ours";\nconst [a, b] = useState(1);'],
  ["a hook of our own", `${REACT}const [a, b] = useWords(1);`],
  // useMemo gives what its function gives: that may be a Set, which has no places.
  ["another hook of React", `${REACT}import { useMemo } from "react";\nconst [a, b] = useMemo(() => new Set([1, 2]), []);`],
  ["a function that hides React's", `${REACT}function f(useState) { const [a] = useState(1); return a; }`],
  ["a part with a value for when it is missing", `${REACT}const [a = 2] = useState(1);`],
  ["the rest of a list", `${REACT}const [...a] = useState(1);`],
])("leaves %s as it is", (_, code) => {
  expect(pairs(code)).toBe(code);
});

it("reads our own files only", () => {
  const code = `${REACT}const [a] = useState(1);`;
  expect(pairs(code, "/app/node_modules/lib/a.js")).toBe(code);
  expect(pairs(code, "/app/a.json")).toBe(code);
});

it("finds no such pair left in the app", () => {
  let found = 0;
  for (const f of readdirSync(path.join(app, "src"), { recursive: true }).filter((f) => /\.tsx?$/.test(f) && !/\.test\.tsx?$/.test(f))) {
    const code = readFileSync(path.join(app, "src", f));
    if (!code.includes("useState")) continue;
    const made = statePairs(path.join(app, "src", f), code).toString("utf8");
    expect(made.match(/\[\w*(, \w+)?\] = use(State|Reducer|Transition)\b/g) ?? [], f).toEqual([]);
    found += made.match(/\b_pair\d+ = /g)?.length ?? 0;
  }
  expect(found).toBeGreaterThan(400);
  // It reads every file of the app, which a busy computer needs long for.
}, 60_000);
