import { describe, expect, it } from "vitest";
import { versionTabs } from "./versions.ts";

const work = (id: string) => ({ id, title: `Work ${id}`, attachments: [] });
const decision = (id: string, title: string) => ({ id, title, attachments: [{ template: "decision" }] as never });

describe("versionTabs", () => {
  it("numbers work versions on their own, so a decision takes no number", () => {
    const tabs = versionTabs([work("a"), decision("d", "Purple sign?"), work("b")]);
    expect(tabs.map((t) => t.label)).toEqual(["Version 1", "? Purple sign?", "Version 2"]);
    expect(tabs.map((t) => t.n)).toEqual([1, undefined, 2]);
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
