import { SCHEMES } from "@cadenza/tokens";
import { expect, it } from "vitest";
import { paperFor } from "./paper.ts";

/** What the editor's dark mode makes of a colour: invert(93%) hue-rotate(180deg). */
function inDark(hex: string): number[] {
  const inverted = [1, 3, 5].map((i) => 0.93 - (0.86 * parseInt(hex.slice(i, i + 2), 16)) / 255);
  return [
    [-0.574, 1.43, 0.144],
    [0.426, 0.43, 0.144],
    [0.426, 1.43, -0.856],
  ].map((row) =>
    Math.round(
      255 *
        Math.min(
          1,
          Math.max(
            0,
            row.reduce((sum, k, i) => sum + k * inverted[i]!, 0),
          ),
        ),
    ),
  );
}

it.each(SCHEMES.map((s) => [s.id, s.dark.colors.sheet] as const))("comes out as the sheet of %s", (_, sheet) => {
  const want = [1, 3, 5].map((i) => parseInt(sheet.slice(i, i + 2), 16));
  // The editor's filter can't go below #121212: a darker sheet gets the darkest it has.
  inDark(paperFor(sheet)).forEach((v, i) => expect(Math.abs(v - want[i]!)).toBeLessThanOrEqual(6));
});

it("stays white for a colour it can't read", () => {
  expect(paperFor("")).toBe("#ffffff");
  expect(paperFor("color-mix(in srgb, red, blue)")).toBe("#ffffff");
});
