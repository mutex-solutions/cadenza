import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReplyView } from "@cadenza/app-transport/api";
import { beforeEach, describe, expect, it } from "vitest";
import { access, key, openArtifact, ownView, threadView } from "./setup.tsx";

const HINT = "cadenza.comment-hint.seen";
const picture = { file: { sha256: "a".repeat(64), size: 1, type: "image/webp", name: "after.webp" } };
const text = (html: string) => ({ md: "", html });

/** A version by an agent with a text and a picture, and what was said about it. */
function blocks(replies: Partial<ReplyView>[] = [], more = 0) {
  const data = {
    template: "ui-change",
    version: 1,
    slots: [
      { name: "summary", block: "text", label: "Summary", value: text("<p>Two tests fail</p>") },
      { name: "after", block: "image", label: "After", value: picture },
    ],
  };
  const view = threadView("t1");
  const post = (n: number) => ({
    ...view.posts[0]!,
    id: `p_${n}`,
    seq: n,
    summary_html: "",
    attachments: [{ index: 0, template: "ui-change", version: 1, data }],
  });
  return {
    ...view,
    posts: Array.from({ length: 1 + more }, (_, i) => post(i + 1)),
    replies: replies.map((r, i): ReplyView => ({
      id: `r_${i + 1}`,
      kind: "comment",
      thread: "t1",
      post: "p_1",
      created_at: Date.now() - 60_000,
      delivered: false,
      ...r,
    })),
  };
}

const at = (block: string, spot: object = {}) => ({ attachment: 0, block, ...spot });
const button = (name: string | RegExp) => screen.findByRole("button", { name });
const buttons = () => [...document.querySelectorAll<HTMLElement>(".cz-comment:not([hidden])")];
const dialog = (name: string) => screen.findByRole("dialog", { name });
const field = (d: HTMLElement) => within(d).getByRole<HTMLTextAreaElement>("textbox");
const REPLIES = "POST /api/v1/replies";

beforeEach(() => {
  localStorage.clear();
});

describe("the comment button of a block", () => {
  it("keeps comment controls in English beside a tagged title and text", async () => {
    const view = blocks();
    view.posts[0]!.lang = "vi";
    openArtifact(view);
    const comment = await button("Comment on Summary");
    expect.soft(comment.closest("[lang]")?.getAttribute("lang")).toBe("en");
    expect(document.querySelector(".post-head h2")?.closest("[lang]")?.getAttribute("lang")).toBe("vi");
    expect(screen.getByText("Two tests fail").closest("[lang]")?.getAttribute("lang")).toBe("vi");
  });

  it("opens that block's comments with the field ready, and sends a comment on that block", async () => {
    const { f } = openArtifact(
      blocks([
        { spot: at("after", { x: 0.5, y: 0.25 }), text: "The field is too low" },
        { spot: at("summary"), text: "Which two?" },
      ]),
      {
        [REPLIES]: () => ({ body: { reply: "r_9" } }),
      },
    );
    expect(await button("1 comment on Summary")).toBeTruthy();
    const opener = await button("1 comment on After");
    fireEvent.click(opener);
    const d = await dialog("After");
    const said = within(within(d).getByRole("group", { name: "Comments on After" }));
    expect(said.getByText("The field is too low")).toBeTruthy();
    expect(said.getByLabelText("Pin 1")).toBeTruthy();
    // The title says which part it is; each comment only where on it.
    expect(said.getByText("on a spot")).toBeTruthy();
    expect(said.queryByText("Comment")).toBeNull();
    expect(said.queryByText("Which two?")).toBeNull();
    expect(document.querySelectorAll("#reply-r_1")).toHaveLength(1);
    expect(document.activeElement).toBe(field(d));
    expect(within(d).getByRole("textbox", { name: "Comment on After" })).toBeTruthy();
    fireEvent.change(field(d), { target: { value: "Move it up" } });
    fireEvent.click(within(d).getByRole("button", { name: "Send" }));
    await screen.findByText("Comment added");
    expect(f.of("POST", "/api/v1/replies")[0]?.body).toMatchObject({
      kind: "comment",
      post_id: "p_1",
      text: "Move it up",
      spot: at("after"),
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.activeElement).toBe(opener);
  });

  it("keeps what you typed for each block on its own when it is closed", async () => {
    openArtifact(blocks());
    fireEvent.click(await button("Comment on Summary"));
    fireEvent.change(field(await dialog("Summary")), { target: { value: "half a thought" } });
    act(() => void fireEvent.keyDown(document.activeElement!, { key: "Escape" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(await button("Comment on After"));
    expect(field(await dialog("After")).value).toBe("");
    act(() => void fireEvent.keyDown(document.activeElement!, { key: "Escape" }));
    fireEvent.click(await button("Comment on Summary"));
    expect(field(await dialog("Summary")).value).toBe("half a thought");
  });

  it("keeps the words when sending fails", async () => {
    openArtifact(blocks(), { [REPLIES]: () => ({ status: 503, body: { error: { kind: "unavailable", message: "Down" } } }) });
    fireEvent.click(await button("Comment on Summary"));
    const d = await dialog("Summary");
    fireEvent.change(field(d), { target: { value: "Why?" } });
    fireEvent.click(within(d).getByRole("button", { name: "Send" }));
    await within(d).findByRole("alert");
    expect(field(d).value).toBe("Why?");
  });

  it("points at a spot on a picture, with the words and the comments still there", async () => {
    const { f } = openArtifact(blocks(), { [REPLIES]: () => ({ body: { reply: "r_9" } }) });
    fireEvent.click(await button("Comment on Summary"));
    expect(within(await dialog("Summary")).queryByRole("button", { name: "Point at a spot" })).toBeNull();
    act(() => void fireEvent.keyDown(document.activeElement!, { key: "Escape" }));

    fireEvent.click(await button("Comment on After"));
    const d = await dialog("After");
    fireEvent.change(field(d), { target: { value: "This label" } });
    fireEvent.click(within(d).getByRole("button", { name: "Point at a spot" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    const area = document.querySelector<HTMLElement>(".cz-pick-area")!;
    area.getBoundingClientRect = () =>
      ({ left: 0, top: 0, width: 200, height: 100, right: 200, bottom: 100, x: 0, y: 0, toJSON() {} }) as DOMRect;
    for (const type of ["pointerdown", "pointerup"])
      area.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true, clientX: 50, clientY: 50 }));
    const again = await dialog("After");
    expect(within(again).getByText("On a spot in After")).toBeTruthy();
    expect(within(again).getByRole("button", { name: "Point again" })).toBeTruthy();
    expect(field(again).value).toBe("This label");
    fireEvent.click(within(again).getByRole("button", { name: "Send" }));
    await screen.findByText("Comment added");
    expect(f.of("POST", "/api/v1/replies")[0]?.body).toMatchObject({ spot: at("after", { x: 0.25, y: 0.5 }), text: "This label" });
  });

  it("comes back to the block when pointing is cancelled with Escape", async () => {
    openArtifact(blocks());
    fireEvent.click(await button("Comment on After"));
    fireEvent.click(within(await dialog("After")).getByRole("button", { name: "Point at a spot" }));
    key("Escape");
    expect(field(await dialog("After"))).toBeTruthy();
  });

  it("is not opened again on another version that was chosen while pointing", async () => {
    const view = blocks([], 1);
    view.posts[0] = { ...view.posts[0]!, attachments: [], summary_html: "<p>No picture</p>" };
    openArtifact(view);
    fireEvent.click(await button("Comment on After"));
    const d = await dialog("After");
    fireEvent.change(field(d), { target: { value: "Too low" } });
    fireEvent.click(within(d).getByRole("button", { name: "Point at a spot" }));
    const tab = (n: number) => screen.getAllByRole("tab").find((t) => t.textContent?.startsWith(`Version ${n}`))!;
    await act(async () => void fireEvent.click(tab(1)));
    expect(tab(1).getAttribute("aria-selected")).toBe("true");
    expect(screen.queryByRole("dialog")).toBeNull();
    // Its words wait on the version they were written on.
    await act(async () => void fireEvent.click(tab(2)));
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(await button("Comment on After"));
    expect(field(await dialog("After")).value).toBe("Too low");
  });

  it("never sends the words when a file of an earlier comment is opened", async () => {
    const { f } = openArtifact(blocks([{ spot: at("after"), text: "see", files: [picture.file] }]), {
      [REPLIES]: () => ({ body: { reply: "r_9" } }),
    });
    fireEvent.click(await button("1 comment on After"));
    const d = await dialog("After");
    fireEvent.change(field(d), { target: { value: "not ready" } });
    expect(within(d).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled).toBe(false);
    const file = within(d).getByRole("button", { name: "after.webp" });
    await act(async () => file.click());
    expect(f.of("POST", "/api/v1/replies")).toHaveLength(0);
  });

  it("keeps this version on screen while its comments are open", async () => {
    const made = openArtifact(blocks());
    fireEvent.click(await button("Comment on Summary"));
    await dialog("Summary");
    made.update(blocks([], 1));
    await act(async () => void (await made.services.sync.refreshThread("t1")));
    expect(document.querySelector('[role="tab"][aria-selected="true"]')?.textContent).toMatch(/^Version 1/);
  });
});

describe("a text without blocks", () => {
  /** Your canvas, in the version an agent made. */
  function canvas(html: string, replies: Partial<ReplyView>[] = []) {
    const own = ownView("canvas");
    const post = {
      ...own.posts[0]!,
      summary_html: html,
      attachments: [],
      made_by: { kind: "agent", agent: "codex", session_id: "s_3f2abc" },
    };
    return { ...own, posts: [post], replies: blocks(replies).replies };
  }

  it("has the button at each heading, and names the heading in the comment", async () => {
    const { f } = openArtifact(
      canvas("<h2>Release notes</h2><p>a</p><h2>Promo codes</h2><p>b</p>", [{ kind: "note", text: "On “Promo codes”: too short" }]),
      {
        [REPLIES]: () => ({ body: { reply: "r_9" } }),
      },
      { access: access({ editors: [{ session_id: "s_3f2abc", agent: "codex", machine: "vm0", by: "grant" }] }) },
    );
    expect(await button("1 comment on Promo codes")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Release notes" })).toBeTruthy();
    fireEvent.click(await button("Comment on Release notes"));
    const d = await dialog("Release notes");
    fireEvent.change(field(d), { target: { value: "Which Monday?" } });
    await waitFor(() => expect(within(d).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled).toBe(false));
    fireEvent.click(within(d).getByRole("button", { name: "Send" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies")).toHaveLength(1));
    const body = f.of("POST", "/api/v1/replies")[0]?.body as object;
    expect(body).toMatchObject({ kind: "note", text: "On “Release notes”: Which Monday?" });
    expect(body).not.toHaveProperty("spot");
  });

  it("counts at the right heading when one comment took the place of another", async () => {
    const said = (label: string) => canvas("<h2>One</h2><h2>Two</h2>", [{ kind: "note", id: `r_${label}`, text: `On “${label}”: Hi` }]);
    const made = openArtifact(said("One"));
    await button("1 comment on One");
    made.update(said("Two"));
    await act(async () => void (await made.services.sync.refreshThread("t1")));
    expect(buttons().map((b) => b.getAttribute("aria-label"))).toEqual(["Comment on One", "1 comment on Two"]);
  });

  it("has them in a Markdown file an agent sent, too", async () => {
    const view = blocks([{ kind: "note", text: "On “Promo codes”: too short" }]);
    const slot = { name: "text", block: "text", label: "Text", value: text("<h2>Release notes</h2><h2>Promo codes</h2>") };
    const attachments = [{ index: 0, template: "note", version: 1, data: { template: "note", version: 1, slots: [slot] } }];
    openArtifact({ ...view, posts: [{ ...view.posts[0]!, attachments }] });
    fireEvent.click(await button("1 comment on Promo codes"));
    expect(within(await dialog("Promo codes")).getByText("too short")).toBeTruthy();
    expect(await button("Comment on Release notes")).toBeTruthy();
  });

  it("without headings has one button after it", async () => {
    openArtifact(canvas("<p>Only words</p>"));
    fireEvent.click(await button("Comment on the text"));
    expect(await dialog("The text")).toBeTruthy();
    expect(buttons()).toHaveLength(1);
  });
});

describe("where there is no button", () => {
  it("is on your own work that no agent touched, and on a copy", async () => {
    openArtifact(ownView("canvas"));
    await waitFor(() => expect(document.querySelector(".cz-slot")).not.toBeNull());
    expect(document.querySelector(".cz-comment")).toBeNull();
  });

  it("is on a copy from someone else", async () => {
    openArtifact({ ...blocks(), origin: { sender: "Lan", fingerprint: "f", title: "x", version: 1, opened_at: 1 } });
    await waitFor(() => expect(document.querySelector(".cz-slot")).not.toBeNull());
    expect(document.querySelector(".cz-comment")).toBeNull();
    // Nor in the menu, or by its key.
    key("c");
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /more/i }));
    expect(await screen.findByRole("menuitem", { name: /Share/ })).toBeTruthy();
    expect(screen.queryByRole("menuitem", { name: /Comment/ })).toBeNull();
  });
});

describe("icon-only comments", () => {
  const says = () => buttons().filter((b) => b.textContent === "Comment").length;

  it("uses icons on the first visit without saving a preference", async () => {
    openArtifact(blocks());
    await button("Comment on Summary");
    expect(says()).toBe(0);
    expect(localStorage.getItem(HINT)).toBeNull();
    fireEvent.click(await button("Comment on After"));
    await dialog("After");
    expect(says()).toBe(0);
  });

  it("shows just the count on a first part that has comments already", async () => {
    openArtifact(blocks([{ spot: at("summary"), text: "Already here" }]));
    expect((await button("1 comment on Summary")).textContent).toBe("1");
  });

  it("does not show on the next visit", async () => {
    localStorage.setItem(HINT, "1");
    openArtifact(blocks());
    await button("Comment on Summary");
    expect(says()).toBe(0);
  });

  it("never saves a preference for a canvas", async () => {
    openArtifact(ownView("canvas"));
    await waitFor(() => expect(document.querySelector(".cz-slot")).not.toBeNull());
    expect(localStorage.getItem(HINT)).not.toBe("1");
  });
});
