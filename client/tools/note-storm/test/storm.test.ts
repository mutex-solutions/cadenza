import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { storm } from "./storm.ts";
import { wordsOf } from "./world.ts";

// NOTE_STORM="1-5000" runs more seeds, or one again that failed.
const [first = 1, last = first] = (process.env.NOTE_STORM ?? "1-1000").split("-").map(Number);
const PARTS = 4;

beforeEach(() => void vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] }));
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("counts whole words: a word that is only the start of another is missing", () => {
  expect(wordsOf("w15x10 a", "b").has("w15x1")).toBe(false);
  expect(wordsOf("a\nw15x1 b").has("w15x1")).toBe(true);
});

for (let part = 0; part < PARTS; part++)
  it(`the web, the phone and an agent on one note lose no word, whatever goes wrong (part ${part + 1})`, { timeout: 600_000 }, async () => {
    const bad: string[] = [];
    for (let seed = first + part; seed <= last && bad.length < 5; seed += PARTS) bad.push(...(await storm(seed)));
    expect(bad).toEqual([]);
  });
