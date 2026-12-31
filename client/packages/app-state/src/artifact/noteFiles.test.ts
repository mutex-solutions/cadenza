import { describe, expect, it } from "vitest";
import { drawingPlaced, NoteFiles } from "./noteFiles.ts";

const file = (name: string) => ({ sha256: `sha-${name}`, size: 1, type: "image/png", name });
const names = (files: { name: string }[]) => files.map((f) => f.name);

describe("the files of a note", () => {
  it("takes the drawing's picture out when its last mention goes", () => {
    const files = new NoteFiles();
    const scene = { ...file("map.excalidraw"), type: "application/octet-stream" };
    const all = [scene, file(`drawing-${scene.sha256}.webp`)];
    const text = "![Map](map.excalidraw)";
    expect(files.of(all, text)).toEqual(all);
    expect(files.of(all, "")).toEqual([]);
    expect(files.of(all, text)).toEqual(all);
  });

  it("leaves out a picture once it was deleted from the text, and has it again after Undo", () => {
    const files = new NoteFiles();
    const all = [file("secret.png"), file("plan.png")];
    const text = "![Picture](secret.png)\n![Picture](plan.png)";
    expect(names(files.of(all, text))).toEqual(["secret.png", "plan.png"]);
    expect(names(files.of(all, "![Picture](plan.png)"))).toEqual(["plan.png"]);
    expect(names(files.of(all, text))).toEqual(["secret.png", "plan.png"]);
  });

  it("finds a drawing's place by its name or by the address of its own file", () => {
    const [map, plan] = ["map", "plan"].map((name) => ({ ...file(`${name}.excalidraw`), type: "application/octet-stream" }));
    const text = `![Map](cadenza-file:${map!.sha256})`;
    expect(drawingPlaced(map!.name, [map!, plan!], text)).toBe(true);
    expect(drawingPlaced(plan!.name, [map!, plan!], text)).toBe(false);
    expect(drawingPlaced(plan!.name, [], "![Plan](plan.excalidraw)")).toBe(true);
  });

  it("does not treat another device's attachment as a deleted picture after mine gets a new name", () => {
    const files = new NoteFiles();
    const local = file("a.png");
    const remote = { ...local, sha256: "other" };
    files.of([local], "![mine](a.png)");
    const merged = [{ ...local, name: "a-2.png" }, remote];
    expect(files.of(merged, "![mine](a-2.png)")).toEqual(merged);
  });

  it("keeps a file the text never named", () => {
    expect(names(new NoteFiles().of([file("report.pdf")], "see the report"))).toEqual(["report.pdf"]);
  });

  it("knows a name with spaces, brackets and marks, however the text writes it", () => {
    for (const [name, written] of [
      ["ảnh nhà.png", "ảnh%20nhà.png"],
      ["shot (1).png", "shot%20%281%29.png"],
      ["shot(1).png", "shot(1).png"],
      ["my shot.png", "<my shot.png>"],
      ["100%.png", "100%.png"],
    ] as const) {
      const files = new NoteFiles();
      expect(names(files.of([file(name)], `a ![x](${written}) b`))).toEqual([name]);
      expect(files.of([file(name)], "a b")).toEqual([]);
    }
  });

  it("reads a long text of unfinished links once", () => {
    for (const body of ["](<".repeat(33_000), "](".repeat(50_000), `](<a>${"](<".repeat(33_000)}`]) {
      const start = performance.now();
      expect(names(new NoteFiles().of([file("a.png")], body))).toEqual(["a.png"]);
      expect(performance.now() - start).toBeLessThan(250);
    }
  });

  it("finds the name after an unfinished one", () => {
    for (const body of ["](<b\n](a.png)", "](( ](a.png)", "]( <a.png>)"]) {
      const files = new NoteFiles();
      files.of([file("a.png")], body);
      expect(files.of([file("a.png")], ""), body).toEqual([]);
    }
  });

  it("does not take a longer name for the one that was deleted", () => {
    const files = new NoteFiles();
    const all = [file("a.png"), file("data.png")];
    files.of(all, "![x](a.png) ![x](data.png)");
    expect(names(files.of(all, "![x](data.png)"))).toEqual(["data.png"]);
  });
});
