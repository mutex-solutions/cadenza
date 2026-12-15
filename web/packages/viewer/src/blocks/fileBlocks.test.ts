import { describe, expect, it } from "vitest";
import { ref } from "../test/fixtures.ts";
import { ctx } from "../test/setup.ts";
import { fileBlock } from "./fileBlocks.ts";

const slot = (block: string, value: unknown) => ({ name: "s", block, label: "Label", value });

describe("fileBlock", () => {
  it("draws each single-file block", () => {
    expect(fileBlock(ctx(), slot("image", { file: ref("a.png", "image/png") })).querySelector("img")).not.toBeNull();
    expect(fileBlock(ctx(), slot("file", { file: ref("a.pdf", "application/pdf") })).querySelector("button")).not.toBeNull();
  });

  it("shows source when the value has no file reference", () => {
    expect(fileBlock(ctx(), slot("video", { file: "nope" })).className).toBe("cz-source");
  });
});
