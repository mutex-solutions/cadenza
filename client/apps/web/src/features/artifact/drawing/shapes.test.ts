import { expect, it, vi } from "vitest";
import { importInline } from "./inline.ts";
import { lean, mend } from "./shapes.ts";

vi.mock("./loadDrawing.ts", () => ({ loadDrawing: async () => ({ pictures: async () => ({ png: async () => new Blob() }) }) }));

const one = (e: Record<string, unknown>) => mend([{ id: "l1", ...e }])[0] as unknown as Record<string, unknown>;

it.each(["line", "arrow", "freedraw"])("gives a %s without points the two its place and size say", (type) => {
  expect(one({ type, width: 160, height: 80 }).points).toEqual([
    [0, 0],
    [160, 80],
  ]);
  expect(one({ type }).points).toHaveLength(2);
});
it.each([null, {}, "0,0", [null], [[0], [1]], [["a", "b"]]])("replaces points the editor can't read: %j", (points) => {
  expect(one({ type: "arrow", points, width: 5, height: 6 }).points).toEqual([
    [0, 0],
    [5, 6],
  ]);
});
it("keeps good points, and gives a freehand line a pressure only when it has none", () => {
  const points = [
    [0, 0],
    [3, 4],
  ];
  expect(one({ type: "line", points }).points).toBe(points);
  expect(one({ type: "freedraw", points }).simulatePressure).toBe(true);
  expect(one({ type: "freedraw", points, pressures: [0.5, 0.5] })).not.toHaveProperty("simulatePressure");
});
it("gives lines a place and text a size, which the editor would draw at NaN", () => {
  expect(one({ type: "line", y: 5 })).toMatchObject({ x: 0, y: 5 });
  // A dot stays a dot: the editor skips it.
  expect(one({ type: "freedraw", points: [[1, 1]] }).points).toEqual([[1, 1]]);
  expect(one({ type: "rectangle", x: "5", width: null, height: 4 })).toEqual({ id: "l1", type: "rectangle", height: 4 });
  expect(one({ type: "text", text: "Quay", height: 80 })).toMatchObject({ fontSize: 20, fontFamily: 6, lineHeight: 1.25 });
  expect(one({ type: "text", text: "Quay", height: 35, fontSize: 28, fontFamily: 1 })).not.toHaveProperty("lineHeight");
  expect(one({ type: "text", text: "Quay", font: "16px Virgil" })).not.toHaveProperty("fontSize");
});
it("drops a field of another kind, which stops the editor", () => {
  const bad = { name: 5, originalText: {}, font: 7, link: true, opacity: "half", strokeWidth: [], scale: [1], crop: 3 };
  expect(one({ type: "frame", ...bad })).toEqual({ id: "l1", type: "frame" });
  const bound = { type: "arrow", id: "a" };
  expect(one({ type: "ellipse", boundElements: [null, bound], opacity: 50, name: "Quay" })).toEqual({
    id: "l1",
    type: "ellipse",
    boundElements: [bound],
    opacity: 50,
    name: "Quay",
  });
});
it("leaves out deleted shapes, broken or not, and lists that are none", () => {
  expect(mend([{ type: "line", isDeleted: true }, { type: "ellipse", isDeleted: true }, null, 5])).toEqual([]);
  expect(one({ type: "ellipse", groupIds: 5, boundElements: "x", boundElementIds: {}, index: "first", plugin: { n: 1 } })).toEqual({
    id: "l1",
    type: "ellipse",
    plugin: { n: 1 },
  });
});
it("writes a shape without what the editor fills in, and with everything else", () => {
  const e = {
    id: "a",
    type: "arrow",
    x: 1,
    y: 0,
    angle: 0,
    index: "a1",
    versionNonce: 5,
    updated: 9,
    seed: 7,
    version: 3,
    groupIds: [],
    boundElements: null,
    link: null,
    endArrowhead: null,
    points: [[0, 0]],
    plugin: { n: 0 },
  };
  expect(lean(e as never)).toEqual({
    id: "a",
    type: "arrow",
    x: 1,
    y: 0,
    seed: 7,
    version: 3,
    endArrowhead: null,
    points: [[0, 0]],
    plugin: { n: 0 },
  });
  expect(lean({ type: "text", text: "Quay", originalText: "Quay" } as never)).toEqual({ type: "text", text: "Quay" });
  expect(lean({ type: "text", text: "Qu\nay", originalText: "Quay" } as never)).toHaveProperty("originalText", "Quay");
});

it("puts the repaired drawing in a note, not the file with the broken line", async () => {
  const sent: File[] = [];
  const upload = async (files: File[]) => {
    sent.push(...files);
    return files.map((f) => ({ name: f.name, type: f.type, size: f.size, sha256: "h" }));
  };
  const source = JSON.stringify({ type: "excalidraw", elements: [{ id: "l1", type: "line", width: 9, height: 0 }] });
  await importInline(new File([source], "map.excalidraw"), upload);
  expect(sent[0]!.name).toBe("map.excalidraw");
  expect(await sent[0]!.text()).toContain('"points":[[0,0],[9,0]]');
});

const asDrawn = (index: unknown, id = "a") => ({
  id,
  type: "rectangle",
  index,
  groupIds: [],
  boundElements: null,
  link: null,
  name: null,
  crop: null,
});
it("leaves shapes as the editor wrote them exactly so", () => {
  const drawing = ["Zz", "a0", "a0V", "a1", "b00"].map((index, i) => asDrawn(index, `s${i}`));
  expect(JSON.stringify(mend(drawing))).toBe(JSON.stringify(drawing));
});
it.each([
  ["a0", "first"],
  ["a0", undefined],
  ["a1", "a0"],
  ["a0", "a0"],
  ["a0", "a10"],
  ["a0", "b1"],
  [`A${"0".repeat(26)}`, "a0"],
])("lets the editor number all shapes again after %j, %j", (one, two) => {
  expect(mend([asDrawn(one), asDrawn(two)]).every((e) => !("index" in e))).toBe(true);
});
