import { describe, expect, it } from "vitest";
import { drawingPlaces } from "./drawingPlaces.ts";
import { NoteFiles } from "./noteFiles.ts";

const scene = (name: string, sha256 = "same") => ({ name, sha256, size: 1, type: "application/octet-stream" });
const [a, b, c] = [scene("a.excalidraw"), scene("b.excalidraw"), scene("c.excalidraw")];
const picture = { name: "drawing-same.webp", sha256: "p", size: 1, type: "image/webp" };
const places = (body: string, files = [a, picture, b, c]) => drawingPlaces(files, body).map((p) => p.file.name[0]);

describe("the drawings a note's text shows", () => {
  it.each([
    ["by name, in the text's order", "![](c.excalidraw) ![](./a.excalidraw)\n![](<b.excalidraw>)", "cab"],
    ["one at two places", "![](b.excalidraw)\n![](b.excalidraw)", "bb"],
    ["by their contents, in the files' order", "![](cadenza-file:same) ![](file:same) ![](cadenza-file:same)", "abc"],
    ["by contents beside a name: another file than the named one", "![](cadenza-file:same)\n![](a.excalidraw)", "ba"],
    ["more often than there are files", "![](cadenza-file:same)".repeat(5), "abcaa"],
    ["not in code", "`![](b.excalidraw)`\n```md\n![](b.excalidraw)\n```\n~~~\n![](b.excalidraw)\n~~~\n![](c.excalidraw)", "c"],
    ["not in code that never ends", "![](a.excalidraw)\n```\n![](b.excalidraw)", "a"],
    ["and no picture or unknown name", "![](drawing-same.webp) ![](d.excalidraw)", ""],
  ])("%s", (_, body, want) => expect(places(body).join("")).toBe(want));

  it("says where each stands", () => {
    const body = "`x` é ![](a.excalidraw) and ![](cadenza-file:same)";
    for (const { at, offset } of drawingPlaces([a, b], body)) expect(body.slice(offset, offset + at.length)).toBe(at);
  });

  it("reads a long text of marks once", () => {
    for (const body of ["`".repeat(100_000), "~~~\n".repeat(25_000), "`a\n".repeat(33_000), "```a".repeat(25_000)]) {
      const start = performance.now();
      places(body);
      expect(performance.now() - start).toBeLessThan(250);
    }
  });
});

it("the picture two drawings share stays while one is in the text, and Undo brings all back", () => {
  const files = new NoteFiles();
  const all = [a, picture, b];
  const both = "![](a.excalidraw)\n![](b.excalidraw)";
  expect(files.of(all, both)).toEqual(all);
  expect(files.of(all, "![](b.excalidraw)")).toEqual([picture, b]);
  expect(files.of(all, "![](a.excalidraw)")).toEqual([a, picture]);
  expect(files.of(all, "")).toEqual([]);
  expect(files.of(all, both)).toEqual(all);
});
