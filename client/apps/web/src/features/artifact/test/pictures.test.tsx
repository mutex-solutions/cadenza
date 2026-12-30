// A picture opens over the artifact: Back closes it, a comment on a spot is written there, and no new version takes its place.
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { beforeEach, expect, it, vi } from "vitest";
import { openArtifact, ownView, question, threadView } from "./setup.tsx";

const picture = (name: string) => ({ sha256: name.padEnd(64, "0"), name, type: "image/png", size: 1000 });
const view = (extra: Partial<ThreadView> = {}): ThreadView => {
  const base = threadView("t1", extra);
  const post = base.posts[0]!;
  const attachments = [
    { index: 0, file: picture("before.png") },
    { index: 1, file: picture("after.png") },
  ];
  return { ...base, posts: [{ ...post, attachments }] };
};
const withFiles = (extra = {}) => ({
  ...Object.fromEntries(
    ["before.png", "after.png", "inline.png"].map((n) => [
      `GET /api/v1/files/${picture(n).sha256}`,
      () => ({ body: { url: `https://files.test/${n}`, expires: Date.now() + 1e7 } }),
    ]),
  ),
  ...extra,
});

beforeEach(() => {
  history.replaceState(null, "", "/a/t1");
  // Pictures here load at once, without a network.
  class Loaded {
    onload?: () => void;
    naturalWidth = 800;
    naturalHeight = 600;
    set src(_: string) {
      queueMicrotask(() => this.onload?.());
    }
  }
  vi.stubGlobal("Image", Loaded);
  (window as unknown as { Image: unknown }).Image = Loaded;
});

/** The browser's Back. */
const goBack = () =>
  act(async () => {
    history.back();
    await new Promise((r) => setTimeout(r));
  });
const openPicture = async (name: string) => {
  fireEvent.click(await screen.findByRole("button", { name: `Open picture: ${name}` }));
  return screen.findByRole("dialog", { name: /^Picture/ });
};
const loaded = async (dialog: HTMLElement) =>
  waitFor(() => expect(within(dialog).getByRole<HTMLButtonElement>("button", { name: "Download picture" }).disabled).toBe(false));

it("opens over the artifact, and Back closes it without leaving", async () => {
  openArtifact(view(), withFiles());
  const push = vi.spyOn(history, "pushState");
  const dialog = await openPicture("after.png");
  expect(dialog.getAttribute("aria-label")).toBe("Picture 2 of 2: after.png");
  expect(push).toHaveBeenCalledTimes(1);
  await goBack();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(location.pathname).toBe("/a/t1");
  expect(document.activeElement).toBe(screen.getByRole("button", { name: "Open picture: after.png" }));
});

it("sends a comment on the whole picture from the picture, which stays open", async () => {
  const sent: unknown[] = [];
  openArtifact(
    view(),
    withFiles({
      "POST /api/v1/replies": (call: { body?: unknown }) => {
        sent.push(typeof call.body === "string" ? JSON.parse(call.body) : call.body);
        return { body: { reply: "r_1" } };
      },
    }),
  );
  const dialog = await openPicture("after.png");
  await loaded(dialog);
  fireEvent.click(within(dialog).getByRole("button", { name: "Comment" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Whole picture" }));
  const words = await screen.findByRole("dialog", { name: "Comment" });
  expect(within(words).getByText("On after.png")).toBeTruthy();
  // At the edge, and the picture isn't darkened.
  expect([...words.parentElement!.classList]).toEqual(["cz-scrim", "clear", "bottom"]);
  const text = within(words).getByRole("textbox");
  // The words' own Esc and arrows are theirs.
  fireEvent.keyDown(text, { key: "ArrowLeft" });
  expect(dialog.getAttribute("aria-label")).toContain("2 of 2");
  fireEvent.change(text, { target: { value: "Move it up" } });
  await waitFor(() => expect(within(words).getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled).toBe(false));
  fireEvent.click(within(words).getByRole("button", { name: "Send" }));
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Comment" })).toBeNull());
  expect(sent).toHaveLength(1);
  expect(sent[0]).toMatchObject({ post_id: "p_1", kind: "comment", text: "Move it up", spot: { attachment: 1 } });
  expect(screen.getByRole("dialog", { name: /^Picture 2 of 2/ })).toBe(dialog);
});

it("Esc leaves the words first, then the picture, and the words are still there the next time", async () => {
  openArtifact(view(), withFiles());
  const dialog = await openPicture("before.png");
  await loaded(dialog);
  const comment = async () => {
    fireEvent.click(within(dialog).getByRole("button", { name: "Comment" }));
    fireEvent.click(within(dialog).getByRole("button", { name: "Whole picture" }));
    return within(await screen.findByRole("dialog", { name: "Comment" })).getByRole<HTMLTextAreaElement>("textbox");
  };
  const text = await comment();
  fireEvent.change(text, { target: { value: "Half a thought" } });
  fireEvent.keyDown(text, { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Comment" })).toBeNull());
  expect(dialog.isConnected).toBe(true);
  expect((await comment()).value).toBe("Half a thought");
  fireEvent.keyDown(screen.getByRole("textbox"), { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Comment" })).toBeNull());
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("offers no comment on your own work, which nobody else reads", async () => {
  const own = ownView("canvas");
  openArtifact({ ...own, posts: view().posts }, withFiles());
  const dialog = await openPicture("before.png");
  await loaded(dialog);
  expect(within(dialog).queryByRole("button", { name: "Comment" })).toBeNull();
});

it("offers no comment on a copy opened from a file: whoever made it never hears of it", async () => {
  openArtifact(view({ origin: { sender: "Mai Tran", fingerprint: "3f2a", title: "Launch notes", version: 3, opened_at: 1 } }), withFiles());
  const dialog = await openPicture("before.png");
  await loaded(dialog);
  expect(within(dialog).queryByRole("button", { name: "Comment" })).toBeNull();
});

it("keeps the version on screen while a picture of it is open", async () => {
  const { update, services } = openArtifact(view(), withFiles());
  await openPicture("before.png");
  const first = view();
  const next = { ...first.posts[0]!, id: "p_2", seq: 2, title: "Second", attachments: [] };
  update({ ...first, posts: [first.posts[0]!, next] });
  await act(async () => void (await services.sync.refreshThread("t1")));
  expect(screen.getByRole("dialog", { name: /^Picture/ })).toBeTruthy();
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
  await waitFor(() => expect(screen.getByRole("tab", { selected: true }).textContent).toMatch(/^Version 2/));
});

it("closes the picture and goes to the comment when its pin is pressed", async () => {
  const reply = {
    id: "r_9",
    post: "p_1",
    kind: "comment",
    text: "Too low",
    spot: { attachment: 1, x: 0.5, y: 0.5 },
    created_at: 1,
  } as unknown as ReplyView;
  openArtifact(view({ replies: [reply] }), withFiles());
  const dialog = await openPicture("after.png");
  await loaded(dialog);
  const comment = document.getElementById("reply-r_9")!;
  comment.scrollIntoView = vi.fn();
  // Found by its label: a picture without a layout is hidden here.
  fireEvent.click(within(dialog).getByLabelText("Comment 1"));
  await waitFor(() => expect(comment.scrollIntoView).toHaveBeenCalled());
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("opens a picture in a canvas's text the same way", async () => {
  const first = view();
  const post = {
    ...first.posts[0]!,
    summary_html: `<p><img src="cadenza-file:${picture("inline.png").sha256}" alt="The new header"></p>`,
    attachments: [{ index: 0, file: picture("inline.png") }],
  };
  openArtifact({ ...first, posts: [post] }, withFiles());
  const dialog = await openPicture("The new header");
  expect(dialog.getAttribute("aria-label")).toBe("Picture: The new header");
  await loaded(dialog);
  expect(within(dialog).getByRole("button", { name: "Comment" })).toBeTruthy();
});

const writeOn = async (dialog: HTMLElement) => {
  fireEvent.click(within(dialog).getByRole("button", { name: "Comment" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Whole picture" }));
  return screen.findByRole("dialog", { name: "Comment" });
};
const box = (words: HTMLElement) => within(words).getByRole<HTMLTextAreaElement>("textbox");
const leave = async (words: HTMLElement) => {
  fireEvent.keyDown(box(words), { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Comment" })).toBeNull());
};

it("keeps the picture open when the connection comes back, and draws the post anew after it", async () => {
  openArtifact(view(), withFiles());
  const dialog = await openPicture("after.png");
  const drawn = screen.getByLabelText("Open picture: after.png");
  await act(async () => {
    window.dispatchEvent(new Event("online"));
    await new Promise((r) => setTimeout(r));
  });
  expect(dialog.isConnected).toBe(true);
  expect(drawn.isConnected).toBe(true);
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
  await waitFor(() => expect(drawn.isConnected).toBe(false));
  expect(await screen.findByLabelText("Open picture: after.png")).toBeTruthy();
});

it("keeps the words begun on one picture away from the others and from the comment on the version", async () => {
  openArtifact(view(), withFiles());
  const dialog = await openPicture("after.png");
  await loaded(dialog);
  const words = await writeOn(dialog);
  fireEvent.change(box(words), { target: { value: "This one is too dark" } });
  await leave(words);
  fireEvent.keyDown(dialog, { key: "ArrowLeft" });
  expect(dialog.getAttribute("aria-label")).toBe("Picture 1 of 2: before.png");
  await loaded(dialog);
  const other = await writeOn(dialog);
  expect(within(other).getByText("On before.png")).toBeTruthy();
  expect(box(other).value).toBe("");
  fireEvent.change(box(other), { target: { value: "And this one too bright" } });
  await leave(other);
  fireEvent.keyDown(dialog, { key: "ArrowRight" });
  await loaded(dialog);
  const again = await writeOn(dialog);
  expect(box(again).value).toBe("This one is too dark");
  await leave(again);
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  fireEvent.keyDown(document.body, { key: "c" });
  expect(box(await screen.findByRole("dialog", { name: "Comment" })).value).toBe("");
});

it.each([true, false])("waits for a picture comment when a new version closes the review (accepted: %s)", async (accepted) => {
  const q = question("q_r", { review: true, choices: undefined });
  const first = view({ questions: [q] });
  const post = first.posts[0]!;
  let finish!: () => void;
  const { update, services, f } = openArtifact(first, {
    ...withFiles(),
    "POST /api/v1/replies": () =>
      new Promise((resolve, reject) => {
        finish = () => (accepted ? resolve({ body: { reply: "r_1" } }) : reject(new Error("offline")));
      }),
  });
  const dialog = await openPicture("after.png");
  await loaded(dialog);
  const words = await writeOn(dialog);
  fireEvent.change(box(words), { target: { value: "Move it up" } });
  const add = within(words).getByRole<HTMLButtonElement>("button", { name: "Send" });
  await waitFor(() => expect(add.disabled).toBe(false));
  fireEvent.click(add);
  await waitFor(() => expect(f.of("POST", "/api/v1/replies")).toHaveLength(1));
  update({ ...first, questions: [{ ...q, status: "replaced" }], posts: [post, { ...post, id: "p_2", seq: 2 }] });
  await act(async () => void (await services.sync.refreshThread("t1")));
  expect(screen.queryByText("Not sent")).toBeNull();
  await act(async () => finish());
  if (!accepted) {
    await leave(words);
    expect(screen.getByLabelText<HTMLTextAreaElement>("What you wrote").value).toBe("after.png: Move it up");
  } else expect(screen.queryByText("Not sent")).toBeNull();
  expect(f.of("POST", "/api/v1/replies")).toHaveLength(1);
});

it("drops the words on a picture that arrived although their answer was lost, and sends them once", async () => {
  const sent: { send_id: string }[] = [];
  const { update, services } = openArtifact(
    view(),
    withFiles({
      "POST /api/v1/replies": (call: { body?: unknown }) => {
        sent.push((typeof call.body === "string" ? JSON.parse(call.body) : call.body) as { send_id: string });
        return { status: 502, body: { error: { code: "bad_gateway", message: "lost" } } };
      },
    }),
  );
  const dialog = await openPicture("after.png");
  await loaded(dialog);
  const words = await writeOn(dialog);
  fireEvent.change(box(words), { target: { value: "Move it up" } });
  const add = within(words).getByRole<HTMLButtonElement>("button", { name: "Send" });
  await waitFor(() => expect(add.disabled).toBe(false));
  fireEvent.click(add);
  await waitFor(() => expect(sent.length).toBeGreaterThan(0));
  await waitFor(() => expect(add.disabled).toBe(false));
  await leave(words);
  expect(new Set(sent.map((s) => s.send_id)).size).toBe(1);
  const reply = {
    id: "r_1",
    post: "p_1",
    kind: "comment",
    text: "Move it up",
    spot: { attachment: 1 },
    send_id: sent[0]!.send_id,
    created_at: 1,
  };
  update(view({ replies: [reply as unknown as ReplyView] }));
  await act(async () => void (await services.sync.refreshThread("t1")));
  expect(box(await writeOn(dialog)).value).toBe("");
});

it("Back while a comment is written closes the comment, then the picture, and never the page", async () => {
  openArtifact(view(), withFiles());
  const dialog = await openPicture("after.png");
  await loaded(dialog);
  await writeOn(dialog);
  await goBack();
  expect(screen.queryByRole("dialog", { name: "Comment" })).toBeNull();
  expect(dialog.isConnected).toBe(true);
  // Closed with Esc, the comment takes its own step along.
  await leave(await writeOn(dialog));
  await act(() => new Promise((r) => setTimeout(r)));
  expect(dialog.isConnected).toBe(true);
  await goBack();
  expect(dialog.isConnected).toBe(false);
  expect(location.pathname).toBe("/a/t1");
});

it("opens a video in a canvas's text, also when it is all there is", async () => {
  const first = view();
  const file = { ...picture("inline.png"), name: "demo.mp4", type: "video/mp4" };
  const post = {
    ...first.posts[0]!,
    summary_html: `<p><img src="cadenza-file:${file.sha256}" alt="The demo"></p>`,
    attachments: [{ index: 0, file }],
  };
  openArtifact({ ...first, posts: [post] }, withFiles());
  fireEvent.click(await screen.findByRole("button", { name: "Play video: demo.mp4" }));
  expect((await screen.findByRole("dialog")).getAttribute("aria-label")).toBe("Video: The demo");
});
