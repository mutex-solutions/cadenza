// What someone is writing on an artifact while it changes under them: it stays with the version and question they started
// it on, is never sent elsewhere, and is still there when it can't be sent.
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { keepComment } from "@cadenza/app-state";
import type { ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { makeServices, press, renderWith } from "../../../app/test/helpers.tsx";
import { words } from "../../../app/unsentStore.ts";
import { forgetWords, HOME } from "../../../app/unsentWords.ts";
import { CommentDialog } from "../CommentDialog.tsx";
import { useAnswers, type Answers } from "../cards/answers.ts";
import { key, openArtifact, question, threadView } from "./setup.tsx";

const p1 = threadView("t1").posts[0]!;
const p2 = { ...p1, id: "p_2", seq: 2, title: "Second", attachments: [] };
const p3 = { ...p2, id: "p_3", seq: 3, title: "Third" };
const reply = (extra: Partial<ReplyView>): ReplyView => ({
  id: "r_1",
  kind: "answer",
  thread: "t1",
  post: "p_1",
  delivered: true,
  created_at: Date.now(),
  ...extra,
});
const sent = () => ({ body: { reply: "r_9" } });
const type = (box: HTMLElement, value: string) => fireEvent.change(box, { target: { value } });
const kept = (k: string) => words.read(HOME, "answer", k);
const version = () => screen.getByRole("tab", { selected: true }).textContent;

function open(view: ThreadView, routes: Parameters<typeof openArtifact>[1] = {}) {
  const made = openArtifact(view, routes);
  const arrives = async (v: ThreadView) => {
    made.update(v);
    await act(async () => {
      await made.services.sync.refreshThread("t1");
    });
  };
  return { ...made, arrives };
}

describe("a comment", () => {
  it("keeps the quote and part with the comment when a review is replaced", async () => {
    const file = { name: "plan.pdf", sha256: "s", size: 1, type: "application/pdf" };
    const post = { ...p1, attachments: [{ index: 0, file }] };
    renderWith(
      <CommentDialog
        post={post}
        posts={[post]}
        agent="Agent"
        spot={{ attachment: 0, quote: "By Friday" }}
        access={{ level: 2, requests: [], names: { machines: [], sessions: [] } }}
        notify={{ done: vi.fn(), changed: vi.fn() }}
        onClose={vi.fn()}
      />,
      makeServices({}).services,
    );
    type(screen.getByRole("textbox"), "Thursday instead");
    cleanup();
    open(threadView("t1", { posts: [post, p2], questions: [question("q_r", { review: true, status: "replaced" })] }));
    const copy = await screen.findByRole<HTMLTextAreaElement>("textbox", { name: "What you wrote" });
    expect(copy.value).toBe("“By Friday” in plan.pdf: Thursday instead");
  });

  it("goes to the version it was started on, says so, and then the page moves to the new one", async () => {
    const view = threadView("t1");
    const { f, arrives } = open(view, { "POST /api/v1/replies": sent });
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = screen.getByRole("dialog", { name: "Comment" });
    type(within(dialog).getByRole("textbox"), "Too long");
    await arrives({ ...view, posts: [p1, p2] });
    expect(within(dialog).getByRole("status").textContent).toBe(
      "There's a newer version. This goes with version 1, the one you were reading.",
    );
    expect(version()).toMatch(/^Version 1/);
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/replies")[0]?.body).toEqual({
        post_id: "p_1",
        kind: "note",
        text: "Too long",
        send_id: expect.any(String),
      }),
    );
    await waitFor(() => expect(version()).toMatch(/^Version 2/));
  });

  it("sent again after its answer was lost goes under the same id, also once the page shows it arrived", async () => {
    const view = threadView("t1");
    const { f, arrives } = open(view, { "POST /api/v1/replies": () => Promise.reject(new Error("connection reset")) as never });
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = within(screen.getByRole("dialog", { name: "Comment" }));
    const bodies = () => f.of("POST", "/api/v1/replies").map((r) => r.body as { text: string; send_id: string });
    const press = async (times: number) => {
      fireEvent.click(dialog.getByRole("button", { name: "Send" }));
      await waitFor(() => expect(bodies()).toHaveLength(times));
      await waitFor(() => expect((dialog.getByRole("button", { name: "Send" }) as HTMLButtonElement).disabled).toBe(false));
    };
    type(dialog.getByRole("textbox"), "Too long");
    await press(1);
    await press(2);
    await arrives({ ...view, replies: [reply({ kind: "note", text: "Too long", send_id: bodies()[0]!.send_id })] });
    await waitFor(() => expect(kept("p_1.comment")).toBeNull());
    await press(3);
    expect(bodies()[0]!.send_id).toMatch(/^s_/);
    expect(new Set(bodies().map((b) => b.send_id)).size).toBe(1);
    type(dialog.getByRole("textbox"), "Too short");
    await press(4);
    expect(bodies()[3]!.send_id).not.toBe(bodies()[0]!.send_id);
    // Thrown away, and the same words written again: another comment.
    type(dialog.getByRole("textbox"), "");
    type(dialog.getByRole("textbox"), "Too short");
    await press(5);
    expect(bodies()[4]!.send_id).not.toBe(bodies()[3]!.send_id);
  });

  it("goes under the id another tab gave the same words after this one opened", async () => {
    const { f } = open(threadView("t1"), { "POST /api/v1/replies": sent });
    await screen.findByRole("heading", { level: 1 });
    const theirs = { text: "Too long", failed: "1" };
    words.keep(HOME, "answer", "p_1.comment", JSON.stringify({ text: "Too long" }));
    key("c");
    const dialog = within(screen.getByRole("dialog", { name: "Comment" }));
    const said = JSON.stringify({ post_id: "p_1", kind: "note", text: "Too long" });
    words.keep(HOME, "answer", "p_1.comment", JSON.stringify({ ...theirs, send_id: "s_other_tab", body: said }));
    fireEvent.click(dialog.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies")).toHaveLength(1));
    expect(f.of("POST", "/api/v1/replies")[0]?.body).toMatchObject({ text: "Too long", send_id: "s_other_tab" });
  });

  it("taken back meanwhile isn't said to be added, and goes as a new one when it is sent again", async () => {
    let answers = 0;
    const { f } = open(threadView("t1"), {
      "POST /api/v1/replies": () => ({ body: ++answers === 1 ? { reply: "r_9", taken_back: true } : { reply: "r_10" } }),
    });
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = within(screen.getByRole("dialog", { name: "Comment" }));
    type(dialog.getByRole("textbox"), "Too long");
    fireEvent.click(dialog.getByRole("button", { name: "Send" }));
    expect((await dialog.findByRole("alert")).textContent).toContain("You took this comment back");
    expect(screen.queryByText("Comment added")).toBeNull();
    expect((dialog.getByRole("textbox") as HTMLTextAreaElement).value).toBe("Too long");
    fireEvent.click(dialog.getByRole("button", { name: "Send" }));
    expect(await screen.findByText("Comment added")).toBeTruthy();
    const ids = f.of("POST", "/api/v1/replies").map((r) => (r.body as { send_id: string }).send_id);
    expect(ids[1]).not.toBe(ids[0]);
  });

  it("not started doesn't hold the page back", async () => {
    const view = threadView("t1", { posts: [p1, p2] });
    const { arrives } = open(view);
    await screen.findByRole("tab", { selected: true });
    await arrives({ ...view, posts: [p1, p2, p3] });
    expect(version()).toMatch(/^Version 3/);
  });
});

describe("an answer half written", () => {
  const asks = (extra = {}) => threadView("t1", { questions: [question("q_1", extra)] });
  const card = () => screen.findByRole("region", { name: /^Claude Code asks/ });

  it("stays on screen when a new version arrives, and goes to its question", async () => {
    const { f, arrives } = open(asks(), { "POST /api/v1/questions/q_1/answer": sent });
    fireEvent.click(within(await card()).getByRole("radio", { name: /Retry once/ }));
    type(within(await card()).getByRole("textbox"), "until Monday");
    await arrives({ ...asks(), posts: [p1, p2] });
    expect(version()).toMatch(/^Version 1/);
    const box = within(await card()).getByRole("textbox") as HTMLTextAreaElement;
    expect(box.value).toBe("until Monday");
    fireEvent.click(within(await card()).getByRole("button", { name: /^Send/ }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]?.body).toEqual({ choice: "Retry once", text: "until Monday" }),
    );
  });

  it("about no version moves along with the latest one", async () => {
    const { arrives } = open(asks({ post_id: undefined }));
    const radio = within(await card()).getByRole("radio", { name: /Retry once/ });
    fireEvent.click(radio);
    radio.focus();
    await arrives({ ...asks({ post_id: undefined }), posts: [p1, p2] });
    expect(version()).toMatch(/^Version 2/);
    expect(
      within(await card())
        .getByRole("radio", { name: /Retry once/ })
        .getAttribute("aria-checked"),
    ).toBe("true");
  });

  it("is kept to copy, with the focus, when the question is answered somewhere else", async () => {
    const { arrives } = open(asks({ choices: undefined }));
    const box = within(await card()).getByRole("textbox");
    box.focus();
    type(box, "Quarantine them");
    const answered = [reply({ question: "q_1", text: "Retry" })];
    await arrives({ ...asks({ choices: undefined, status: "answered" }), replies: answered });
    const kept = await screen.findByRole("region", { name: "Not sent Retry or quarantine?" });
    expect(within(kept).getByRole("status").textContent).toContain("already answered");
    const words = within(kept).getByRole("textbox") as HTMLTextAreaElement;
    expect(words.value).toBe("Quarantine them");
    // Letters still being typed land in a box, not on the page's keys.
    expect(document.activeElement).toBe(words);
    fireEvent.click(within(kept).getByRole("button", { name: "Discard" }));
    await waitFor(() => expect(screen.queryByRole("region", { name: /^Not sent/ })).toBeNull());
  });

  it("isn't called unsent while its own answer is on the way", async () => {
    let answer: (v: unknown) => void = () => {};
    const { arrives } = open(asks(), {
      "POST /api/v1/questions/q_1/answer": () => new Promise((done) => (answer = done)) as never,
    });
    fireEvent.click(within(await card()).getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(within(await card()).getByRole("button", { name: /^Send/ }));
    await arrives({ ...asks({ status: "answered" }), replies: [reply({ question: "q_1", choice: "Retry once" })] });
    expect(await screen.findByRole("region", { name: /^Your answer/ })).toBeTruthy();
    expect(screen.queryByRole("region", { name: /^Not sent/ })).toBeNull();
    await act(async () => answer(sent()));
    expect(screen.queryByRole("region", { name: /^Not sent/ })).toBeNull();
  });

  it("does not show a stored answer as Not sent after losing the response", async () => {
    const { arrives } = open(asks({ choices: undefined }), {
      "POST /api/v1/questions/q_1/answer": () => Promise.reject(new Error("connection reset")),
    });
    const form = within(await card());
    type(form.getByRole("textbox"), "  **Monday**  ");
    fireEvent.click(form.getByRole("button", { name: /^Send/ }));
    await form.findByText("The server didn't respond, so this may have gone through. Check before you try again.");

    const answered = asks({ choices: undefined, status: "answered" });
    await arrives({ ...answered, replies: [reply({ question: "q_1", text: "**Monday**", delivered: false })] });

    expect(await screen.findByRole("region", { name: /^Your answer/ })).toBeTruthy();
    expect(screen.queryByRole("region", { name: /^Not sent/ })).toBeNull();
    expect(kept("q_1")).toBeNull();
  });

  it("is still there when the page is opened again, to be sent once more if nobody knows it arrived", async () => {
    const view = asks({ choices: undefined });
    const { f } = open(view, { "POST /api/v1/questions/q_1/answer": () => new Promise<never>(() => undefined) });
    const form = within(await card());
    type(form.getByRole("textbox"), "Monday");
    fireEvent.click(form.getByRole("button", { name: /^Send/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(1));
    // What a page opened now would find.
    expect(JSON.parse(kept("q_1") ?? "")).toMatchObject({ note: "Monday", failed: "1" });
    expect(kept("q_1")).not.toContain("sending");
  });

  it("isn't written back by a send that fails after signing out", async () => {
    let drop = () => {};
    open(asks({ choices: undefined }), {
      "POST /api/v1/questions/q_1/answer": () => new Promise((_, reject) => (drop = () => reject(new Error("connection reset")))),
    });
    const form = within(await card());
    type(form.getByRole("textbox"), "Ana's note");
    fireEvent.click(form.getByRole("button", { name: /^Send/ }));
    await waitFor(() => expect(kept("q_1")).toContain("Ana's note"));
    forgetWords();
    await act(async () => drop());
    expect(kept("q_1")).toBeNull();
    // Nor does that send hide what is written later.
    cleanup();
    words.keep(HOME, "answer", "q_1", JSON.stringify({ note: "Later" }));
    open(asks({ choices: undefined, status: "dismissed" }));
    expect(await screen.findByRole("region", { name: /^Not sent/ })).toBeTruthy();
  });

  it("clears kept words when the answer is visible before the request fails", async () => {
    let drop = () => {};
    const { arrives } = open(asks(), {
      "POST /api/v1/questions/q_1/answer": () =>
        new Promise((_, reject) => {
          drop = () => reject(new Error("connection reset"));
        }),
    });
    const form = within(await card());
    fireEvent.click(form.getByRole("radio", { name: /Retry once/ }));
    fireEvent.click(form.getByRole("button", { name: /^Send/ }));
    await arrives({ ...asks({ status: "answered" }), replies: [reply({ question: "q_1", choice: "Retry once" })] });
    expect(await screen.findByRole("region", { name: /^Your answer/ })).toBeTruthy();

    await act(async () => drop());

    expect(screen.queryByRole("region", { name: /^Not sent/ })).toBeNull();
    expect(kept("q_1")).toBeNull();
  });
});

describe("a request for changes", () => {
  const review = (extra = {}) =>
    threadView("t1", { questions: [question("q_r", { review: true, choices: undefined, text_html: "<p>Turn it on?</p>", ...extra })] });

  it("is kept when the new version closes its review", async () => {
    const { f, arrives } = open(review());
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    key("c");
    type(within(screen.getByRole("dialog")).getByRole("textbox"), "Keep the old copy");
    await arrives({ ...review({ status: "dismissed" }), posts: [p1, p2] });
    const kept = await screen.findByRole("region", { name: "Not sent Turn it on?" });
    expect(version()).toMatch(/^Version 1/);
    expect(within(kept).getByRole("status").textContent).toContain("A new version arrived");
    expect(document.activeElement).toBe(within(kept).getByRole("textbox"));
    expect(f.of("POST", "/api/v1/questions/q_r/answer")).toHaveLength(0);
  });

  it("as a correction is kept when a new version makes it too late", async () => {
    const answered = { ...review({ status: "answered" }), replies: [reply({ question: "q_r", verdict: "approve" })] };
    const { arrives } = open(answered);
    const card = await screen.findByRole("region", { name: "Your answer Turn it on?" });
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    fireEvent.click(within(card).getByRole("button", { name: "Request changes" }));
    type(within(screen.getByRole("dialog")).getByRole("textbox"), "Not yet");
    await arrives({ ...answered, posts: [p1, p2] });
    const kept = await screen.findByRole("region", { name: "Not sent Turn it on?" });
    expect((within(kept).getByRole("textbox") as HTMLTextAreaElement).value).toBe("Not yet");
  });

  it("written before you approve isn't unsent afterwards", async () => {
    const { arrives } = open(review(), { "POST /api/v1/questions/q_r/answer": sent });
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    key("c");
    const box = within(screen.getByRole("dialog")).getByRole("textbox");
    type(box, "Hm");
    fireEvent.keyDown(box, { key: "Escape" });
    key("a");
    expect(await screen.findByText("Approved. Sent to Claude Code")).toBeTruthy();
    await arrives({ ...review({ status: "answered" }), replies: [reply({ question: "q_r", verdict: "approve" })] });
    expect(screen.queryByRole("region", { name: /^Not sent/ })).toBeNull();
  });

  it("names the part in its words on a server that would drop it", async () => {
    const file = { name: "plan.pdf", sha256: "s", size: 1, type: "application/pdf" };
    const view = { ...review(), posts: [{ ...p1, attachments: [{ index: 0, file }] }] };
    const { f } = open(view, {
      "POST /api/v1/questions/q_r/answer": sent,
      "GET /api/v1/version": () => ({ body: { server: "0.3.1" } }),
    });
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    key("c");
    const dialog = screen.getByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "plan.pdf" }));
    type(within(dialog).getByRole("textbox"), "Crop it");
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_r/answer")[0]?.body).toEqual({
        verdict: "request_changes",
        text: "On plan.pdf: Crop it",
        post_id: "p_1",
      }),
    );
  });
});

describe("two answers on one version", () => {
  const ask = (id: string, text: string) => question(id, { status: "answered", text_html: `<p>${text}</p>`, choices: ["Yes", "No"] });
  const view = threadView("t1", {
    questions: [ask("q_1", "Use dark mode?"), ask("q_2", "Show annotations?")],
    replies: [reply({ question: "q_1", choice: "Yes" }), reply({ id: "r_2", question: "q_2", choice: "Yes" })],
  });

  it("each say what was asked, and a correction goes to the one named", async () => {
    const { f } = open(view, { "POST /api/v1/questions/q_2/answer": sent });
    expect(await screen.findByRole("region", { name: "Your answer Use dark mode?" })).toBeTruthy();
    const card = screen.getByRole("region", { name: "Your answer Show annotations?" });
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    const choices = within(card).getByRole("form", { name: "Show annotations?" });
    fireEvent.click(within(choices).getByRole("radio", { name: /No/ }));
    fireEvent.click(within(card).getByRole("button", { name: /^Send/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_2/answer")[0]?.body).toEqual({ choice: "No", again: true }));
  });

  it("open the form of a correction on a double click, and leave it open", async () => {
    open(view);
    const card = await screen.findByRole("region", { name: "Your answer Show annotations?" });
    press(within(card).getByRole("button", { name: "Answer again" }));
    press(within(card).getByRole("button", { name: "Cancel" }), 2);
    expect(within(card).getByRole("form")).toBeTruthy();
    press(within(card).getByRole("button", { name: "Cancel" }));
    expect(within(card).queryByRole("form")).toBeNull();
  });

  it("close the form of a correction once the agent has it", async () => {
    const { arrives } = open(view, { "POST /api/v1/questions/q_2/answer": sent });
    const name = { name: "Your answer Show annotations?" };
    const card = await screen.findByRole("region", name);
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    fireEvent.click(within(card).getByRole("radio", { name: /No/ }));
    fireEvent.click(within(card).getByRole("button", { name: /^Send/ }));
    expect(await screen.findByText(/^Correction sent/)).toBeTruthy();
    const fix = (delivered: boolean) => reply({ id: "r_3", question: "q_2", choice: "No", correction: true, delivered });
    await arrives({ ...view, replies: [...view.replies, fix(false)] });
    await arrives({ ...view, replies: [...view.replies, fix(true)] });
    const corrected = screen.getByRole("region", name);
    expect(within(corrected).getByRole("button", { name: "Answer again" })).toBeTruthy();
    expect(within(corrected).queryByRole("form")).toBeNull();
  });

  it("open a half-written correction again after a new version took its place", async () => {
    const { arrives } = open(view);
    const card = await screen.findByRole("region", { name: "Your answer Show annotations?" });
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    fireEvent.click(within(card).getByRole("radio", { name: /No/ }));
    await arrives({ ...view, posts: [p1, p2] });
    fireEvent.click(screen.getByRole("tab", { name: /^Version 2/ }));
    expect(screen.queryByRole("region", { name: /^Your answer/ })).toBeNull();
    fireEvent.click(screen.getByRole("tab", { name: /^Version 1/ }));
    const again = await screen.findByRole("region", { name: "Your answer Show annotations?" });
    expect(within(again).getByRole("radio", { name: /No/ }).getAttribute("aria-checked")).toBe("true");
  });

  it("does not reopen a correction that was picked up after the response was lost", async () => {
    localStorage.setItem("cadenza.answer.q_2.again", JSON.stringify({ choice: "No", failed: "1" }));
    open({ ...view, replies: [...view.replies, reply({ id: "r_3", question: "q_2", choice: "No", correction: true })] });

    const card = await screen.findByRole("region", { name: "Your answer Show annotations?" });
    expect(within(card).getByRole("button", { name: "Answer again" })).toBeTruthy();
    expect(within(card).queryByRole("form")).toBeNull();
    expect(sessionStorage.getItem("cadenza.answer.q_2.again")).toBeNull();
    expect(kept("q_2.again")).toBeNull();
  });
});

describe("words changed while they are being sent", () => {
  const ends: [string, (done: (v: unknown) => void, fail: (e: Error) => void) => void][] = [
    ["fails", (_, fail) => fail(new Error("connection reset"))],
    ["arrives", (done) => done(sent())],
  ];
  /** A route that answers when told to. */
  function held(end: (typeof ends)[number][1]) {
    let settle = () => {};
    const route = () => new Promise((done, fail) => (settle = () => end(done, fail))) as never;
    return { route, settle: () => act(async () => settle()) };
  }

  it.each(ends)("stay in an answer when the send before %s", async (_name, end) => {
    const { route, settle } = held(end);
    const { f } = open(threadView("t1", { questions: [question("q_1", { choices: undefined })] }), {
      "POST /api/v1/questions/q_1/answer": route,
    });
    const form = within(await screen.findByRole("region", { name: /^Claude Code asks/ }));
    type(form.getByRole("textbox"), "sent");
    fireEvent.click(form.getByRole("button", { name: /^Send/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(1));
    type(form.getByRole("textbox"), "next");
    await settle();
    expect(JSON.parse(kept("q_1") ?? "")).toEqual({ note: "next" });
  });

  it.each(ends)("stay in a comment when the send before %s", async (_name, end) => {
    const { route, settle } = held(end);
    const { f } = open(threadView("t1"), { "POST /api/v1/replies": route });
    await screen.findByRole("heading", { level: 1 });
    key("c");
    const dialog = within(screen.getByRole("dialog", { name: "Comment" }));
    type(dialog.getByRole("textbox"), "sent");
    fireEvent.click(dialog.getByRole("button", { name: "Send" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies")).toHaveLength(1));
    type(dialog.getByRole("textbox"), "next");
    await settle();
    const left = JSON.parse(kept("p_1.comment") ?? "");
    expect(left).toMatchObject({ text: "next" });
    expect(left.failed).toBeUndefined();
  });
});

describe("words whose send was cut off as the page closed", () => {
  const cutOff = (k: string, w: object) => words.keep(HOME, "answer", k, JSON.stringify({ ...w, failed: "1" }));

  it("say that they were not sent, until they are changed", async () => {
    cutOff("q_1", { note: "Monday" });
    open(threadView("t1", { questions: [question("q_1", { choices: undefined })] }));
    const form = within(await screen.findByRole("region", { name: /^Claude Code asks/ }));
    expect(form.getByRole("status").textContent).toBe("Not sent yet. Your text is still here to send.");
    type(form.getByRole("textbox"), "Tuesday");
    expect(form.queryByRole("status")).toBeNull();
  });

  it("are not offered again when they are a comment that did arrive", async () => {
    cutOff("p_1.comment", { text: "Too long" });
    open(threadView("t1", { replies: [reply({ kind: "note", text: "Too long" })] }));
    await screen.findByRole("heading", { level: 1 });
    await waitFor(() => expect(kept("p_1.comment")).toBeNull());
    key("c");
    expect((within(screen.getByRole("dialog")).getByRole("textbox") as HTMLTextAreaElement).value).toBe("");
  });

  it("are cleared too when this page still holds what somebody wrote there before signing out", async () => {
    open(threadView("t1"));
    await screen.findByRole("heading", { level: 1 });
    key("c");
    type(within(screen.getByRole("dialog")).getByRole("textbox"), "Ana's words");
    forgetWords();
    cleanup();
    cutOff("p_1.comment", { text: "Too long" });
    open(threadView("t1", { replies: [reply({ kind: "note", text: "Too long" })] }));
    await screen.findByRole("heading", { level: 1 });
    await waitFor(() => expect(kept("p_1.comment")).toBeNull());
  });

  it("say so in the comment box when they did not", async () => {
    cutOff("p_1.comment", { text: "Too long" });
    open(threadView("t1"));
    await screen.findByRole("heading", { level: 1 });
    key("c");
    expect(within(screen.getByRole("dialog")).getByRole("status").textContent).toMatch(/^Not sent yet/);
  });
});

describe("another tab with the same question", () => {
  const asks = threadView("t1", { questions: [question("q_1", { choices: undefined })] });
  const name = `cadenza.unsent/${HOME}/answer/q_1`;
  /** The other tab writes, then sends: this one hears of the second. */
  const sends = (text: string) =>
    act(async () => {
      const oldValue = JSON.stringify({ note: text, failed: "1" });
      localStorage.removeItem(name);
      window.dispatchEvent(new StorageEvent("storage", { key: name, oldValue, newValue: null }));
    });
  const write = async (text: string) => {
    const made = open(asks);
    type(within(await screen.findByRole("region", { name: /^Claude Code asks/ })).getByRole("textbox"), text);
    return made;
  };

  it("leaves what was written here, on the screen and in the browser, when it sends its own answer", async () => {
    const { arrives } = await write("A long answer");
    await sends("Monday");
    expect(kept("q_1")).toContain("A long answer");
    await arrives({
      ...asks,
      questions: [question("q_1", { choices: undefined, status: "answered" })],
      replies: [reply({ question: "q_1", text: "Monday" })],
    });
    const card = await screen.findByRole("region", { name: /^Not sent/ });
    expect((within(card).getByRole("textbox") as HTMLTextAreaElement).value).toBe("A long answer");
  });

  it("clears the same words, and writes nothing back once someone signed out there", async () => {
    await write("Monday");
    await sends("Monday");
    expect(kept("q_1")).toBeNull();
    cleanup();
    await write("Ana's words");
    localStorage.setItem("cadenza.unsent-mark/", "signed out in the other tab");
    await sends("Ana's words, older");
    expect(kept("q_1")).toBeNull();
  });
});

describe("another tab with a list on the same version", () => {
  const list = (key: string) => (JSON.parse(kept(key) ?? "{}") as { list?: string }).list ?? "";
  /** What the other tab keeps under the same key, on top of what is there. */
  const adds = (k: string, comment: object) => {
    const before = JSON.parse(list(k) || "[]") as object[];
    localStorage.setItem(`cadenza.unsent/${HOME}/answer/${k}`, JSON.stringify({ list: JSON.stringify([...before, comment]) }));
  };

  it("keeps the comment it began on another part while this one is written on", async () => {
    const heading = "On “Two”";
    const view = threadView("t1");
    open({ ...view, posts: [{ ...view.posts[0]!, attachments: [], summary_html: "<h2>One</h2><h2>Two</h2>" }] });
    fireEvent.click(await screen.findByRole("button", { name: "Comment on One" }));
    const box = within(await screen.findByRole("dialog")).getByRole("textbox");
    type(box, "first");
    adds("p_1.spots", { id: "-1:text:Two", text: heading });
    type(box, "first, longer");
    expect(list("p_1.spots")).toContain(heading);
    expect(list("p_1.spots")).toContain("first, longer");
  });

  it("keeps the comment it put in the queue when this one queues more", () => {
    let store: Answers | undefined;
    function Queue() {
      store = useAnswers();
      return null;
    }
    renderWith(<Queue />, makeServices({}).services);
    act(() => keepComment(store!, "p_1", { text: "mine" }));
    adds("p_1.comments", { id: "other", text: "from the other tab" });
    act(() => keepComment(store!, "p_1", { text: "mine too" }));
    expect((JSON.parse(list("p_1.comments")) as { text: string }[]).map((c) => c.text)).toEqual(["mine", "from the other tab", "mine too"]);
  });
});

describe("the server", () => {
  const path = "/api/v1/artifacts/t1/unsent";
  it("hears that words wait here, and that they went, never the words", async () => {
    const { f } = open(threadView("t1", { questions: [question("q_1")] }), {
      [`POST ${path}`]: () => ({ body: {} }),
      "POST /api/v1/questions/q_1/answer": sent,
    });
    const card = await screen.findByRole("region", { name: /^Claude Code asks/ });
    expect(f.of("POST", path)).toEqual([]);
    fireEvent.click(within(card).getByRole("radio", { name: /Retry once/ }));
    await waitFor(() => expect(f.of("POST", path).map((c) => c.body)).toEqual([{ unsent: true }]));
    fireEvent.click(within(card).getByRole("button", { name: /^Send/ }));
    await waitFor(() => expect(f.of("POST", path).map((c) => c.body)).toEqual([{ unsent: true }, { unsent: false }]));
  });

  it("stops following this browser's unsent words when the source is cleared", async () => {
    const close = vi.fn();
    vi.stubGlobal(
      "BroadcastChannel",
      class {
        close = close;
        postMessage = vi.fn();
      },
    );
    try {
      const { services, f } = open(threadView("t1", { questions: [question("q_stopped")] }), {
        [`POST ${path}`]: () => ({ body: {} }),
      });
      await screen.findByRole("region", { name: /^Claude Code asks/ });
      cleanup();
      await services.sync.clear();
      words.keep(HOME, "answer", "q_stopped", JSON.stringify({ choice: "Retry once" }));
      await act(async () => {
        window.dispatchEvent(new StorageEvent("storage", { key: words.nameOf(HOME, "answer", "q_stopped") }));
      });
      expect.soft(close).toHaveBeenCalledOnce();
      expect(f.of("POST", path)).toHaveLength(0);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  // The server knows the browser, not its tabs, so they tell each other.
  it("hears again that words wait here when another tab's are gone, and the other tabs hear when these go", async () => {
    // Its own question: the pages of earlier tests still follow theirs.
    const { f } = open(threadView("t1", { questions: [question("q_tabs")] }), {
      [`POST ${path}`]: () => ({ body: {} }),
      "POST /api/v1/questions/q_tabs/answer": sent,
    });
    const card = await screen.findByRole("region", { name: /^Claude Code asks/ });
    const said = () => f.of("POST", path).map((c) => (c.body as { unsent: boolean }).unsent);
    const heard: unknown[] = [];
    const other = new BroadcastChannel("cadenza.unsent");
    other.onmessage = (e) => heard.push(e.data);
    try {
      fireEvent.click(within(card).getByRole("radio", { name: /Retry once/ }));
      await waitFor(() => expect(said()).toEqual([true]));
      other.postMessage("t1");
      await waitFor(() => expect(said()).toEqual([true, true]));
      expect(heard).toEqual([]);
      fireEvent.click(within(card).getByRole("button", { name: /^Send/ }));
      await waitFor(() => expect(heard).toEqual(["t1"]));
      expect(said()).toEqual([true, true, false]);
    } finally {
      other.close();
    }
  });
});
