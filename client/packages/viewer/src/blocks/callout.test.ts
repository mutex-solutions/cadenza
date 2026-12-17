import { describe, expect, it } from "vitest";
import { md } from "../test/fixtures.ts";
import { ctx } from "../test/setup.ts";
import { callout } from "./callout.ts";

describe("callout", () => {
  it("keeps a known tone and marks itself a note", () => {
    const el = callout(ctx(), { tone: "danger", text: md("Careful") });
    expect(el.dataset.tone).toBe("danger");
    expect(el.classList.contains("cz-tone-danger")).toBe(true);
    expect(el.getAttribute("role")).toBe("note");
    expect(el.textContent).toBe("Careful");
  });

  it("falls back to info for an unknown tone", () => {
    expect(callout(ctx(), { tone: "loud", text: md("x") }).dataset.tone).toBe("info");
  });
});
