// Bold and Italic on random lines, against a slow and simple reading: each line is built from its words and marks, so
// where every mark begins and ends is known without looking for it.
import { EditorState } from "@codemirror/state";
import { expect, it } from "vitest";
import { noteConfig } from "./config.ts";
import { fences } from "./fences.ts";
import { selectionHere } from "./here.ts";

type Kind = "bold" | "italic" | "code";
interface Mark {
  kind: Kind;
  from: number;
  to: number;
}
const STARS = { bold: "**", italic: "*", code: "`" } as const;

/** The same numbers on every run (mulberry32). */
function numbers(seed: number) {
  let a = seed;
  return (below: number): number => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return Math.floor((((t ^ (t >>> 14)) >>> 0) / 4294967296) * below);
  };
}

function randomLine(below: (n: number) => number) {
  const marks: Mark[] = [];
  let text = "";
  const add = (around: Kind[]) => {
    for (let n = 1 + below(around.length ? 3 : 5), i = 0; i < n; i++) {
      if (i) text += " ";
      const kind = (["bold", "italic", "code"] as const)[below(5)];
      if (!kind || around.includes(kind)) {
        text += ["a", "bc", "def"][below(3)];
        continue;
      }
      text += STARS[kind];
      const from = text.length;
      if (kind === "code") text += ["x", "*x*", "x **y"][below(3)];
      else add([...around, kind]);
      const to = text.length;
      marks.push({ kind, from, to });
      // "***a***" is both bold in italic and italic in bold.
      const other = kind === "bold" ? "italic" : "bold";
      const [own, inner] = [STARS[kind].length, STARS[other].length];
      if (kind !== "code" && marks.some((m) => m.kind === other && m.from - inner === from && m.to + inner === to)) {
        marks.push({ kind: other, from: from - own + inner, to: to + own - inner });
      }
      text += STARS[kind];
    }
  };
  add([]);
  return { text, marks };
}

it("Bold and Italic are on just where both ends of a selection stand in the same marks, on 2,000 random lines", () => {
  const below = numbers(3);
  const config = noteConfig.of({ titleLine: false, pictureUrl: () => null, announce: () => undefined });
  const wrong: string[] = [];
  const seen = { on: 0, off: 0 };
  for (let n = 0; n < 2000; n++) {
    const { text, marks } = randomLine(below);
    for (let k = 0; k < 10; k++) {
      const [anchor, head] = [below(text.length + 1), below(text.length + 1)];
      const [from, to] = [Math.min(anchor, head), Math.max(anchor, head)];
      const told = selectionHere(EditorState.create({ doc: text, selection: { anchor, head }, extensions: [fences, config] }));
      for (const kind of ["bold", "italic"] as const) {
        const on = marks.some((m) => m.kind === kind && m.from <= from && to <= m.to);
        seen[on ? "on" : "off"]++;
        if (told[kind] !== on) wrong.push(`${kind}: ${text.slice(0, from)}|${text.slice(from, to)}|${text.slice(to)}`);
      }
    }
  }
  expect(wrong).toEqual([]);
  expect(Math.min(seen.on, seen.off)).toBeGreaterThan(4000);
});

// The server's Markdown renderer supplies the expected tags. Vary word lengths and the surrounding letters,
// keeping the neighbours together: two runs meeting in the middle need not mean two separate spans.
const rendered = [
  ["*cat***dog**", "<em>cat</em><strong>dog</strong>"],
  ["**cat***dog*", "<strong>cat</strong><em>dog</em>"],
  ["*cat**dog*", "<em>cat**dog</em>"],
  ["*un*happy and care*less*", "<em>un</em>happy and care<em>less</em>"],
  ["pre__cat__post", "pre__cat__post"],
  ["a ``b ` **word** ` c`` d", "a <code>b ` **word** ` c</code> d"],
] as const;

it("reads prefixes, suffixes and touching words as the server renders them", () => {
  const below = numbers(42);
  const config = noteConfig.of({ titleLine: false, pictureUrl: () => null, announce: () => undefined });
  for (let i = 0; i < 500; i++) {
    let doc = "a".repeat(below(5));
    let drawn = doc;
    for (let j = 0; j < 3; j++) {
      const [source, html] = rendered[below(rendered.length)]!;
      const suffix = j === 2 ? "z".repeat(below(5)) : [" and ", "x", "more"][below(3)];
      doc += source + suffix;
      drawn += html + suffix;
    }
    let at = 0;
    for (const { 0: word, index } of drawn.matchAll(/<[^>]+>|[a-z]+/g)) {
      if (word.startsWith("<")) continue;
      const anchor = doc.indexOf(word, at);
      at = anchor + word.length;
      const inside = (tag: string) => drawn.lastIndexOf(`<${tag}>`, index) > drawn.lastIndexOf(`</${tag}>`, index);
      const here = selectionHere(EditorState.create({ doc, selection: { anchor, head: at }, extensions: [fences, config] }));
      expect([here.bold, here.italic], `${doc}: ${word}`).toEqual([inside("strong"), inside("em")]);
    }
  }
});
