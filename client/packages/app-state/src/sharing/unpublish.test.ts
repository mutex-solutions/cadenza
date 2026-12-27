import { describe, expect, it, vi } from "vitest";
import { publishedAgainText, setPublished, unpublishedText } from "./unpublish.ts";

const caller = (answers: Record<string, unknown>) => {
  const call = vi.fn(async (name: string) => answers[name]);
  return { client: { call } as unknown as Parameters<typeof setPublished>[0], call };
};

describe("Unpublish", () => {
  it("says which public pages it closed", () => {
    expect(unpublishedText({ closed: [] })).toBe("Unpublished.");
    expect(unpublishedText({ closed: [{ id: "a", host: "Cadenza Hosted" }] })).toBe(
      "Unpublished. Its public page on Cadenza Hosted is off.",
    );
    expect(unpublishedText({ closed: [{ id: "a" }, { id: "b" }] })).toBe("Unpublished. Its 2 public pages are off.");
  });

  it("says who still has it", () => {
    expect(unpublishedText({ closed: [], people: 1 })).toBe("Unpublished. Not changed: 1 person.");
    expect(unpublishedText({ closed: [{ id: "a" }], people: 2, copies: 1, links: 1 })).toBe(
      "Unpublished. Its public page is off. Not changed: 2 people, 1 sent copy and 1 share link.",
    );
  });

  it("never says that a page is closed when an older server left it open", async () => {
    const { client } = caller({});
    expect((await setPublished(client, "t1", false)).text).toMatch(/public pages stay open/);
  });

  it("opens with Undo just the pages it closed", async () => {
    const { client, call } = caller({ "artifact-unpublish": { closed: [{ id: "p1" }, { id: "p2" }] } });
    await (await setPublished(client, "t1", false)).undo();
    expect(call).toHaveBeenLastCalledWith("artifact-publish", { params: { id: "t1" }, body: { open: ["p1", "p2"] } });
  });
});

describe("Publish again", () => {
  it("says that public pages are still off, and where to turn them on", () => {
    expect(publishedAgainText({})).toBe("Published again");
    expect(publishedAgainText({ pages_off: 1 })).toBe(
      "Agents can read it again. Its public page is still off: turn it on under Share → Publish.",
    );
    expect(publishedAgainText({ pages_off: 2 })).toMatch(/2 public pages are still off: turn them on/);
  });

  it("names no page to open, and its Undo closes none", async () => {
    const { client, call } = caller({ "artifact-publish": { pages_off: 1 } });
    const { undo } = await setPublished(client, "t1", true);
    expect(call).toHaveBeenLastCalledWith("artifact-publish", { params: { id: "t1" }, body: {} });
    await undo();
    expect(call).toHaveBeenLastCalledWith("artifact-unpublish", { params: { id: "t1" }, body: { keep_pages: true } });
  });
});
