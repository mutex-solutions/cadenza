import { describe, expect, it } from "vitest";
import { ctx } from "../test/setup.ts";
import { source } from "./source.ts";

describe("source", () => {
  it("shows the slot value as pretty JSON", () => {
    const el = source(ctx(), { name: "s", block: "x", label: "L", value: { a: 1 } });
    expect(el.className).toBe("cz-source");
    expect(el.textContent).toBe('{\n  "a": 1\n}');
  });

  it("shows nothing for an undefined value", () => {
    expect(source(ctx(), { name: "s", block: "x", label: "L", value: undefined }).textContent).toBe("");
  });
});
