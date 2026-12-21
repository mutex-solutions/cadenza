import { describe, expect, it } from "vitest";
import { versionTabs, workVersion } from "./versions.ts";

const work = (id: string, title = "Checkout", summary?: string) => ({ id, title, summary, attachments: [] });
const decision = (id: string, title: string) => ({ id, title, attachments: [{ template: "decision" }] as never });

describe("versionTabs", () => {
  it("numbers work versions on their own, so a decision takes no number", () => {
    const tabs = versionTabs([work("a"), decision("d", "Purple sign?"), work("b")], [], "Checkout");
    expect(tabs.map((t) => t.label)).toEqual(["Version 1", "? Purple sign?", "Version 2"]);
    expect(tabs.map((t) => t.n)).toEqual([1, undefined, 2]);
  });

  it("titles a version by its own title, else by the first line of the agent's summary", () => {
    const tabs = versionTabs(
      [
        work("a", "Checkout"),
        work("b", "Layout options"),
        work("c", "checkout ", "## The promo field now sits under the total, so checkout is one step.\n\nMore."),
        work("d", "Version 4: **not** Markdown"),
        work("e", "Round 5", "\n- Renamed the `Coupon` [label](https://example.com)."),
        work("f", "Version 6"),
      ],
      [],
      "Checkout",
    );
    expect(tabs.map((t) => t.label)).toEqual([
      "Version 1",
      "Version 2 · Layout options",
      "Version 3 · The promo field now sits unde…",
      "Version 4 · **not** Markdown",
      "Version 5 · Renamed the Coupon label",
      "Version 6",
    ]);
    expect(tabs.map((t) => t.n)).toEqual([1, 2, 3, 4, 5, 6]);
  });

  it("leaves out a title several versions share: it tells none of them apart", () => {
    const tabs = versionTabs([work("a", "Draft"), work("b", "draft", "Tighter copy."), work("c", "Final")], [], "Checkout");
    expect(tabs.map((t) => t.label)).toEqual(["Version 1", "Version 2 · Tighter copy", "Version 3 · Final"]);
  });

  it("counts a question the source marks, whatever it is made of", () => {
    const posts = [work("a"), { ...work("q", "Which layout?"), question_only: true }, work("b")];
    expect(versionTabs(posts, [], "Checkout").map((t) => t.label)).toEqual(["Version 1", "? Which layout?", "Version 2"]);
    expect(workVersion(posts, "b")).toBe(2);
    expect(workVersion(posts, "q")).toBeUndefined();
    expect(workVersion(posts, undefined)).toBeUndefined();
  });

  it("marks a decision answered and shortens a long question", () => {
    const tabs = versionTabs(
      [decision("d1", "Should the checkout keep the old flow for one more week?"), decision("d2", "")],
      [
        { post_id: "d1", status: "answered" },
        { post_id: "d2", status: "open" },
      ],
    );
    expect(tabs.map((t) => t.label)).toEqual(["✓ Should the checkout k…", "? Question"]);
  });
});
