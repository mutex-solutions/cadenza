import { describe, expect, it } from "vitest";
import { md } from "../test/fixtures.ts";
import { ctx } from "../test/setup.ts";
import { choices } from "./choices.ts";

describe("choices", () => {
  it("draws each option with its points for and against", () => {
    const el = choices(ctx(), [{ title: "A", text: md("Fast"), pros: ["cheap"], cons: ["loud"] }, { title: "B" }]);
    const [a, b] = el.querySelectorAll(".cz-choice");
    expect(a?.querySelector("h4")?.textContent).toBe("A");
    expect(a?.querySelector(".cz-pros li")?.textContent).toBe("cheap");
    expect(a?.querySelector(".cz-cons .cz-points-label")?.textContent).toBe("Against");
    expect(b?.querySelector(".cz-pros, .cz-cons, .cz-md")).toBeNull();
  });
});
