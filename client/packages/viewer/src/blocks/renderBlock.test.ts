import { describe, expect, it } from "vitest";
import { md } from "../test/fixtures.ts";
import { ctx } from "../test/setup.ts";
import { renderBlock } from "./renderBlock.ts";

const slot = (block: string, value: unknown) => ({ name: "s", block, label: "Label", value });

describe("renderBlock", () => {
  it("hands a known block to its drawer", () => {
    expect(renderBlock(ctx(), slot("text", md("hi"))).classList.contains("cz-md")).toBe(true);
    expect(renderBlock(ctx(), slot("list", [md("a")])).className).toBe("cz-list");
  });

  it("shows an unknown block, or an inherited property name, as source", () => {
    expect(renderBlock(ctx(), slot("sparkle", 1)).className).toBe("cz-source");
    expect(renderBlock(ctx(), slot("toString", 1)).className).toBe("cz-source");
  });
});
