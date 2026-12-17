// @vitest-environment node
import { describe, expect, it } from "vitest";
import { drawIcon } from "../scripts/make-icons.mjs";

describe("make-icons", () => {
  it("writes a valid PNG of the right size", () => {
    const png = drawIcon(48);
    expect(png.subarray(1, 4).toString()).toBe("PNG");
    expect(png.readUInt32BE(16)).toBe(48);
    expect(png.readUInt32BE(20)).toBe(48);
  });
});
