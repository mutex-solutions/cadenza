import { describe, expect, it } from "@jest/globals";
import { shapeOf } from "./shape";

describe("shapeOf", () => {
  it("keeps Terminal's boxes", () => {
    expect(shapeOf("terminal")).toMatchObject({ groupRadius: 4, ruled: false, chipRadius: 4 });
  });
  it("gives Red Pencil rules, Studio bars and shadows, Soft pills", () => {
    expect(shapeOf("redpencil")).toMatchObject({ groupRadius: 0, ruled: true });
    expect(shapeOf("studio")).toMatchObject({ shadow: true, needBar: true, rowWeight: "700", groupRadius: 18 });
    expect(shapeOf("soft")).toMatchObject({ shadow: true, chipRadius: 999, searchRadius: 999, groupRadius: 22 });
    expect(shapeOf("graphite").groupRadius).toBe(16);
  });
});
