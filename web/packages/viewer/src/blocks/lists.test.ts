import { describe, expect, it } from "vitest";
import { md } from "../test/fixtures.ts";
import { ctx } from "../test/setup.ts";
import { checklist, links, list } from "./lists.ts";

describe("lists", () => {
  it("checklist marks done and open items for sight and screen readers", () => {
    const el = checklist(ctx(), [{ done: true, text: md("Ship") }, { text: md("Test") }]);
    const items = el.querySelectorAll("li");
    expect(items[0]?.dataset.done).toBe("true");
    expect(items[0]?.textContent).toBe("✓Done: Ship");
    expect(items[1]?.textContent).toBe("To do: Test");
  });

  it("list draws one item per entry", () => {
    expect(list(ctx(), [md("a"), md("b")]).querySelectorAll("li")).toHaveLength(2);
  });

  it("links fall back to the URL as title", () => {
    const el = links(ctx(), [{ url: "https://a.test/" }, { url: "https://b.test/", title: "B" }]);
    expect([...el.querySelectorAll("a")].map((a) => a.textContent)).toEqual(["https://a.test/", "B"]);
  });

  it("draws an empty list for a value that is not a list", () => {
    expect(links(ctx(), "nope").children).toHaveLength(0);
  });
});
