import { expect, it } from "vitest";
import { scrollFor, scrollForLine } from "./scrollFor";

const frame = { y: 100, height: 400 };

it.each([
  ["all of it is in sight", { y: 200, height: 100 }, 0],
  ["its end is hidden", { y: 420, height: 200 }, 120],
  ["it is taller than the frame: its top stays", { y: 300, height: 900 }, 200],
  ["its top is above the frame already", { y: 50, height: 900 }, 0],
])("scrolls by what is needed when %s", (_, part, by) => {
  expect(scrollFor(part, frame)).toBe(by);
});

it.each([
  ["all of the field is in sight", { y: 200, height: 100 }, { y: 270, height: 30 }, 0],
  ["the end of a field that fits is hidden", { y: 420, height: 200 }, { y: 430, height: 30 }, 120],
  ["the field is taller than the frame and you write at its end", { y: 300, height: 900 }, { y: 1170, height: 30 }, 700],
  ["you write in the part of it that is in sight", { y: 50, height: 900 }, { y: 300, height: 30 }, 0],
  ["you write above what is in sight", { y: 50, height: 900 }, { y: 60, height: 30 }, -40],
])("shows the line you write in when %s", (_, part, line, by) => {
  expect(scrollForLine(part, line, frame)).toBe(by);
});
