import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { unanswered } from "./unanswered.ts";
import { storm } from "./storm.ts";
import { wordsOf } from "./world.ts";

// NOTE_STORM="1-5000" runs more seeds, or one again that failed.
const [first = 1, last = first] = (process.env.NOTE_STORM ?? "1-1000").split("-").map(Number);
const PARTS = 4;

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
  // The web app's pages are looked at.
  vi.stubGlobal("document", { visibilityState: "visible" });
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("counts whole words: a word that is only the start of another is missing", () => {
  expect(wordsOf("w15x10 a", "b").has("w15x1")).toBe(false);
  expect(wordsOf("a\nw15x1 b").has("w15x1")).toBe(true);
});

it("leaving an already closed tab cannot undo a rename that reached it after closing", async () => {
  expect((await storm(424806858)).bad).toEqual([]);
});

it.each([2962761723, 2963254812, 2962002786])("a page that is gone writes nothing over the next one's words (%i)", async (seed) => {
  expect((await storm(seed)).bad).toEqual([]);
});

for (let part = 0; part < PARTS; part++)
  it(`the web, the phone and an agent on one note lose no word, whatever goes wrong (part ${part + 1})`, { timeout: 600_000 }, async () => {
    const bad: string[] = [];
    const twice = new Set<number>();
    let seeds = 0;
    for (let seed = first + part; seed <= last && bad.length < 5; seed += PARTS, seeds++) {
      const out = await storm(seed);
      bad.push(...out.bad);
      if (out.twice.length) twice.add(seed);
    }
    if (process.env.NOTE_STORM) process.stdout.write(`part ${part}: ${seeds} seeds, ${twice.size} twice, ${bad.length} failures\n`);
    expect(bad).toEqual([]);
    expect([...twice].length, `a line twice in seeds ${[...twice].join(" ")}`).toBeLessThanOrEqual(Math.max(1, seeds / 60));
  });

for (let part = 0; part < PARTS; part++)
  it(`announces every undone unanswered edit (part ${part + 1})`, { timeout: 600_000 }, async () => {
    let lost = 0;
    let missed = 0;
    let falseWarnings = 0;
    const examples: number[] = [];
    for (let seed = first + part; seed <= last; seed += PARTS) {
      const out = await unanswered(seed);
      if (out.lost) {
        lost++;
        if (!out.announced) missed++;
      } else if (out.warned) falseWarnings++;
      if ((out.lost ? !out.announced : out.warned) && examples.length < 5) examples.push(seed);
    }
    if (process.env.NOTE_STORM)
      process.stdout.write(`part ${part}: ${lost} lost edits, ${missed} missed, ${falseWarnings} false warnings\n`);
    expect({ missed, falseWarnings }, `seeds ${examples.join(" ")}`).toEqual({ missed: 0, falseWarnings: 0 });
  });
