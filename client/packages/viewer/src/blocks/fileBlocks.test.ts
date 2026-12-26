import { describe, expect, it } from "vitest";
import { ref } from "../test/fixtures.ts";
import { ctx } from "../test/setup.ts";
import { compare } from "./compare.ts";
import { fileBlock } from "./fileBlocks.ts";

const slot = (block: string, value: unknown) => ({ name: "s", block, label: "Label", value });

describe("fileBlock", () => {
  it("draws each single-file block", () => {
    expect(fileBlock(ctx(), slot("image", { file: ref("a.png", "image/png") })).querySelector("img")).not.toBeNull();
    expect(fileBlock(ctx(), slot("file", { file: ref("a.pdf", "application/pdf") })).querySelector("button")).not.toBeNull();
  });

  it("reads what a picture shows, or the slot's name when it doesn't say", () => {
    const file = ref("a.png", "image/png");
    const alt = (value: unknown) => fileBlock(ctx(), slot("image", value)).querySelector("img")?.getAttribute("alt");
    expect(alt({ file, alt: "The total above one form" })).toBe("The total above one form");
    expect([alt({ file }), alt({ file, alt: "  " }), alt({ file, alt: 3 })]).toEqual(["Label", "Label", "Label"]);
    const both = compare(ctx(), slot("compare", { before: { file, alt: "Two forms" }, after: { file } }));
    expect([...both.querySelectorAll("img")].map((i) => i.getAttribute("alt")).sort()).toEqual(["After", "Before: Two forms"]);
  });

  it("shows source when the value has no file reference", () => {
    expect(fileBlock(ctx(), slot("video", { file: "nope" })).className).toBe("cz-source");
  });
});
