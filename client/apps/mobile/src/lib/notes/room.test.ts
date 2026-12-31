import { describe, expect, it } from "vitest";
import { noteRoom } from "./room";

const typing = { keyboardUp: true, scale: 1 };

describe("noteRoom", () => {
  it.each([
    ["an Android phone on its side", 122],
    ["an iPhone on its side", 173],
  ])("gives %s to the text, and what three lines don't need to messages", (_, left) => {
    expect(noteRoom({ ...typing, left, sideways: true })).toEqual({ low: true, spare: left - 100 });
  });

  it("keeps the bars when the keyboard is down, however low the page is", () => {
    expect(noteRoom({ left: 122, keyboardUp: false, sideways: true, scale: 1 })).toEqual({ low: false });
  });

  it.each([1, 2, 3.57])("keeps the bars of an upright phone with text at %d", (scale) => {
    expect(noteRoom({ ...typing, left: 268, sideways: false, scale })).toEqual({ low: false });
  });

  it("keeps the bars of a small tablet on its side until three lines no longer fit beside them", () => {
    expect(noteRoom({ ...typing, left: 304, sideways: true })).toEqual({ low: false });
    expect(noteRoom({ ...typing, left: 304, sideways: true, scale: 2 }).low).toBe(true);
  });

  it("counts the toolbar border and scales the space above the lines with the text", () => {
    expect(noteRoom({ ...typing, left: 240, sideways: true }).low).toBe(true);
    expect(noteRoom({ ...typing, left: 241, sideways: true }).low).toBe(false);
    expect(noteRoom({ ...typing, left: 330, sideways: true, scale: 2 }).low).toBe(true);
  });

  it("gives everything to the text when three lines can't fit", () => {
    expect(noteRoom({ ...typing, left: 122, sideways: true, scale: 3 })).toEqual({ low: true, spare: 0 });
  });
});

/** What the keyboard leaves of a page held upright, inside the safe area. */
const FOLD_COVER = 751 - 28 - 24 - 350;
const SMALL = 565 - 24 - 24 - 275;
const PHONE_800 = 800 - 24 - 24 - 300;
const PHONE_891 = 891 - 28 - 24 - 320;
const TABLET = 1280 - 28 - 24 - 300;

describe("noteRoom held upright", () => {
  const oneLine = (left: number, files: number, scale = 1, attaching = false) =>
    !!noteRoom({ ...typing, left, sideways: false, files, scale, attaching }).oneLine;

  it.each([
    ["the cover of a Fold", FOLD_COVER, 1, [false, false, true, true]],
    ["the cover of a Fold with large text", FOLD_COVER, 2, [false, true, true, true]],
    ["360 × 565", SMALL, 1, [false, true, true, true]],
    ["360 × 565 with large text", SMALL, 2, [false, true, true, true]],
    ["360 × 800", PHONE_800, 1, [false, false, true, true]],
    ["411 × 891", PHONE_891, 1, [false, false, false, true]],
    ["a tablet", TABLET, 1, [false, false, false, false]],
  ])("puts the files of %s in one line when three lines of text don't fit beside them", (_, left, scale, expected) => {
    expect([0, 1, 4, 10].map((files) => oneLine(left, files, scale))).toEqual(expected);
  });

  it("leaves the text more room than the list did, and three lines on the cover of a Fold", () => {
    const bars = 48 + 32 + 60 + 1;
    expect(FOLD_COVER - bars - 45).toBeGreaterThanOrEqual(100);
    expect(FOLD_COVER - bars - (13 + 3 * 6 + 4 * 46)).toBeLessThan(0);
  });

  it("counts an upload under way, which alone is less than the one line", () => {
    const left = 141 + (13 + 3 * 6 + 4 * 46) + 100;
    expect(oneLine(left, 4)).toBe(false);
    expect(oneLine(left, 4, 1, true)).toBe(true);
    expect(oneLine(SMALL, 0, 1, true)).toBe(false);
  });

  it("goes by the room the text really has when a bar wrapped", () => {
    expect(noteRoom({ ...typing, left: PHONE_891, sideways: false, files: 4, short: true })).toEqual({ low: false, oneLine: true });
    expect(noteRoom({ ...typing, left: PHONE_891, sideways: false, files: 0, short: true })).toEqual({ low: false });
  });

  it("keeps the list when the keyboard is down", () => {
    expect(noteRoom({ keyboardUp: false, left: SMALL, sideways: false, scale: 2, files: 10 })).toEqual({ low: false });
  });
});
