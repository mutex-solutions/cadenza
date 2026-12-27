import { describe, expect, it, vi } from "vitest";
import { publishedAgainText, publishedHint, publishedOrNot, setPublished, unpublishedLine, unpublishedText } from "./unpublish.ts";

const caller = (answers: Record<string, unknown>) => {
  const call = vi.fn(async (name: string) => answers[name]);
  return { client: { call } as unknown as Parameters<typeof setPublished>[0], call };
};

it("hears of its own artifact alone that it was unpublished or published again", () => {
  const heard = (kind: string, thread: string) => publishedOrNot({ kind, thread }, "t1");
  expect(heard("artifact.unpublished", "t1") && heard("artifact.published", "t1")).toBe(true);
  expect(heard("artifact.unpublished", "t2") || heard("post.added", "t1")).toBe(false);
});

describe("Unpublish", () => {
  it("says which public pages it closed", () => {
    expect(unpublishedText({ closed: [] })).toBe("Unpublished.");
    expect(unpublishedText({ closed: [{ id: "a", host: "Cadenza Hosted" }] })).toBe(
      "Unpublished. Its public page on Cadenza Hosted is off.",
    );
    expect(unpublishedText({ closed: [{ id: "a" }, { id: "b" }] })).toBe("Unpublished. Its 2 public pages are off.");
  });

  it("says which share links it closed and sends their ids only on Undo", async () => {
    const { client, call } = caller({ "artifact-unpublish": { closed: [], closed_links: ["l1", "l2"] } });
    const result = await setPublished(client, "t1", false);
    expect(result.text).toBe("Unpublished. 2 share links are off.");
    await result.undo();
    expect(call).toHaveBeenLastCalledWith("artifact-publish", { params: { id: "t1" }, body: { open: ["l1", "l2"] } });
    const { client: again } = caller({ "artifact-publish": { links_off: 1 } });
    expect((await setPublished(again, "t1", true)).text).toBe(
      "Agents can read it again. 1 share link is still off. Turn it on under Share.",
    );
  });

  it("says who still has it", () => {
    expect(unpublishedText({ closed: [], people: 1 })).toBe("Unpublished. 1 person still has access.");
    expect(unpublishedText({ closed: [], people: 1, copies: 2 })).toBe("Unpublished. 1 person still has access. 2 sent copies stay.");
    expect(unpublishedText({ closed: [{ id: "a" }], people: 2, copies: 1, links: 1 })).toBe(
      "Unpublished. Its public page is off. 2 people still have access. 1 sent copy stays. 1 share link still works.",
    );
  });

  it("never says that a page is closed when an older server left it open", async () => {
    const { client } = caller({});
    expect((await setPublished(client, "t1", false)).text).toMatch(/public pages and share links still work/);
  });

  it("opens with Undo just the pages it closed", async () => {
    const { client, call } = caller({ "artifact-unpublish": { closed: [{ id: "p1" }, { id: "p2" }] } });
    await (await setPublished(client, "t1", false)).undo();
    expect(call).toHaveBeenLastCalledWith("artifact-publish", { params: { id: "t1" }, body: { open: ["p1", "p2"] } });
  });
});

describe("Publish again", () => {
  it("says before the press that public pages stay off, in the menu and on the page", () => {
    expect(publishedHint(true)).toBe("Agents can read it again. Public pages and share links stay off");
    // A page on a server that was away may still be open: nothing here says that it is closed.
    expect(unpublishedLine).toBe("Hidden from agents. Check public pages and links under Share.");
  });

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
