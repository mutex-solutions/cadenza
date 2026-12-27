import { expect, it } from "vitest";
import { drawingConflict, drawingLimit, drawingTime, embeddedPage, unsaveableShape } from "./drawingWords.ts";

it("names the drawing, local time and writer only when known", () => {
  expect(embeddedPage("Plan")).toBe("Plan has a web page embedded in it. Remove it in Excalidraw first.");
  expect(unsaveableShape("A web page")).toBe("A web page can't be saved in a drawing. It's selected: delete it, then save again.");
  expect(drawingTime("09:15")).toBe("09:15 on this device.");
  expect(drawingConflict(2, "Mai")).toBe("Mai saved version 2 while you were drawing. Yours isn't saved yet.");
  expect(drawingConflict(2)).toBe("Version 2 was saved while you were drawing. Yours isn't saved yet.");
});

it("names the limit a drawing is over, with both numbers", () => {
  expect(drawingLimit("shapes", 5001, 5000)).toBe("This drawing has 5,001 shapes. It can have up to 5,000.");
  expect(drawingLimit("pictures", 21, 20)).toBe("This drawing has 21 pictures. It can have up to 20.");
  expect(drawingLimit("bytes", 2 * 1024 * 1024 + 1, 2 * 1024 * 1024)).toBe("This drawing is 2.1 MB. It can have up to 2 MB.");
});
