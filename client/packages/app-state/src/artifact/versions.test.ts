import { describe, expect, it } from "vitest";
import { exportTitle, newerLine, versionOnScreen, versionTabs, workVersion } from "./versions.ts";

const work = (id: string, title = "Checkout", summary?: string) => ({ id, title, summary, attachments: [] });
const decision = (id: string, title: string) => ({ id, title, attachments: [{ template: "decision" }] as never });

it("uses the current title for the latest export and when an older post has no title", () => {
  const posts = [
    { ...work("a", ""), seq: 1 },
    { ...work("b", "Draft"), seq: 2 },
    { ...work("c", "Before rename"), seq: 3 },
  ];
  expect(exportTitle("Current", posts, 2)).toBe("Draft");
  expect(exportTitle("Current", posts, 1)).toBe("Current");
  expect(exportTitle("Current", posts, 3)).toBe("Current");
  expect(exportTitle("Current", posts)).toBe("Current");
});

it("keeps the latest work title when a decision follows Round 2", () => {
  const posts = [
    { ...work("a", "Checkout"), seq: 1 },
    { ...work("b", "Round 2"), seq: 2 },
    { ...decision("c", "Ship it?"), seq: 3 },
  ];
  expect(exportTitle("Checkout", posts, 2)).toBe("Checkout");
  expect(exportTitle("Checkout", posts, 3)).toBe("Checkout");
});

it("keeps the label of a link with a long address", () => {
  const summary = `[Design](https://example.org/${"section/".repeat(65)})`;
  expect(versionTabs([work("a", "Checkout", summary)], [], "Checkout")[0]?.label).toBe("Version 1 · Design");
});

it("shortens a summary with many unmatched brackets", () => {
  const summary = "Plan " + "[".repeat(100_000);
  expect(versionTabs([work("a", "Checkout", summary)], [], "Checkout")[0]?.label).toBe(`Version 1 · Plan ${"[".repeat(24)}…`);
});

it("reads at most 4096 characters of a summary line for a version title", () => {
  const summary = "Plan".padEnd(4096) + "notes";
  expect(versionTabs([work("a", "Checkout", summary)], [], "Checkout")[0]?.label).toBe("Version 1 · Plan");
});

describe("versionTabs", () => {
  it("does not turn a drawing's labels into version titles", () => {
    const file = { name: "plan.excalidraw", type: "application/octet-stream", size: 10, sha256: "j", drawing: { shapes: 1 } };
    const posts = ["a", "b"].map((id) => ({ ...work(id, "Checkout", "Station"), attachments: [{ index: 1, file }] }));
    expect(versionTabs(posts, [], "Checkout", "drawing").map((t) => t.label)).toEqual(["Version 1", "Version 2"]);
  });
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
      "Version 3 · The promo field now sits…",
      "Version 4 · **not** Markdown",
      "Version 5 · Renamed the Coupon label",
      "Version 6",
    ]);
    expect(tabs.map((t) => t.n)).toEqual([1, 2, 3, 4, 5, 6]);
  });

  it("says which version one repeats, by the numbers in the list, and leaves that one its title", () => {
    const at = (seq: number, title: string, restored_from?: number) => ({ ...work(`p${seq}`, title), seq, restored_from });
    const tabs = versionTabs(
      [
        { ...decision("d", "Which?"), seq: 1 },
        at(2, "Layout options"),
        at(3, "Colours"),
        at(4, "Layout options", 2),
        at(5, "Layout options", 4),
      ],
      [],
      "Checkout",
    );
    expect(tabs.map((t) => t.label)).toEqual([
      "? Which?",
      "Version 1 · Layout options",
      "Version 2 · Colours",
      "Version 3 · restored from version 1",
      "Version 4 · restored from version 3",
    ]);
  });

  it("falls back to what the version's template opens with: its summary, verdict or headline", () => {
    const filled = (id: string, ...slots: unknown[]) => ({
      id,
      title: "Checkout",
      attachments: [{ index: 0, template: "ui-change", data: { template: "ui-change", slots } }],
    });
    const text = (md: string, name = "summary") => ({ name, block: "text", label: "Summary", value: { md, html: `<p>${md}</p>` } });
    const tabs = versionTabs(
      [
        filled(
          "a",
          { name: "after", block: "image", value: { file: {} } },
          text("The label still says **Coupon**; I kept the old copy for now."),
        ),
        { ...filled("b", text("From the template")), summary: "From the post." },
        filled("c", {
          name: "verdict",
          block: "callout",
          value: { tone: "danger", text: { md: "**2 of 214 failed.** Both are in checkout." } },
        }),
        filled(
          "d",
          { name: "summary", block: "text", value: { md: 3 } },
          { name: "steps", block: "list", value: [{ md: "Moved the field" }] },
        ),
        {
          id: "e",
          title: "Checkout",
          attachments: [
            { index: 0, data: null },
            { index: 1, file: { sha256: "ab", size: 1, type: "image/png", name: "a.png" } },
          ],
        },
        work("f", "Supercalifragilisticexpialidocious and more"),
      ],
      [],
      "Checkout",
    );
    expect(tabs.map((t) => t.label)).toEqual([
      "Version 1 · The label still says Coupon…",
      "Version 2 · From the post",
      "Version 3 · 2 of 214 failed. Both are in…",
      "Version 4",
      "Version 5",
      "Version 6 · Supercalifragilisticexpialido…",
    ]);
  });

  it("leaves out a title several versions share: it tells none of them apart", () => {
    const tabs = versionTabs([work("a", "Draft"), work("b", "draft", "Tighter copy."), work("c", "Final")], [], "Checkout");
    expect(tabs.map((t) => t.label)).toEqual(["Version 1", "Version 2 · Tighter copy", "Version 3 · Final"]);
  });

  it("leaves out a first line that the version beside it has too, also across a question", () => {
    const note = (id: string, line: string) => work(id, "Checkout", `${line}\n\n${id}`);
    const tabs = versionTabs(
      [
        note("a", "Call Mai"),
        note("b", "Call Mai"),
        decision("d", "Which?"),
        note("c", "Call Mai"),
        note("e", "Call Lan"),
        note("f", "Call Mai"),
      ],
      [],
      "Checkout",
    );
    expect(tabs.map((t) => t.label)).toEqual([
      "Version 1",
      "Version 2",
      "? Which?",
      "Version 3",
      "Version 4 · Call Lan",
      "Version 5 · Call Mai",
    ]);
  });

  it("counts a question the source marks, whatever it is made of", () => {
    const posts = [work("a"), { ...work("q", "Which layout?"), question_only: true }, work("b")];
    expect(versionTabs(posts, [], "Checkout").map((t) => t.label)).toEqual(["Version 1", "? Which layout?", "Version 2"]);
    expect(workVersion(posts, "b")).toBe(2);
    expect(workVersion(posts, "q")).toBeUndefined();
    expect(workVersion(posts, undefined)).toBeUndefined();
    expect(["a", "q", "b", undefined].map((id) => versionOnScreen(posts, id))).toEqual([1, 1, 2, 2]);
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

describe("the line about a newer version", () => {
  it("names a work version by its number, and a decision as a question", () => {
    const posts = [{ id: "a" }, { id: "d", question_only: true }, { id: "b" }];
    expect(newerLine(posts, "b")).toBe("Version 2 is here");
    expect(newerLine(posts, "d")).toBe("A new question is here");
  });
});
