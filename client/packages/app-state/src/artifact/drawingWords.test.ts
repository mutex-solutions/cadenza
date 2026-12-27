import { expect, it } from "vitest";
import { drawingConflict, drawingTime, embeddedPage, unsaveableShape } from "./drawingWords.ts";

it("names the drawing, local time and writer only when known", () => {
  expect(embeddedPage("Plan")).toBe("Plan has a web page embedded in it. Remove it in Excalidraw first.");
  expect(unsaveableShape("A web page")).toBe("A web page can't be saved in a drawing. It's selected: delete it, then save again.");
  expect(drawingTime("09:15")).toBe("09:15 on this device.");
  expect(drawingConflict(2, "Mai")).toBe("Mai saved version 2 while you were drawing. Yours isn't saved yet.");
  expect(drawingConflict(2)).toBe("Version 2 was saved while you were drawing. Yours isn't saved yet.");
});
