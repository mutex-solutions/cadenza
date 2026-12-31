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
