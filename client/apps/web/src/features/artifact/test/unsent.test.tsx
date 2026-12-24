// What someone is writing on an artifact while it changes under them: it stays with the version and question they started
// it on, is never sent elsewhere, and is still there when it can't be sent.
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { ReplyView, ThreadView } from "@cadenza/app-transport/api";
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
    fireEvent.click(within(dialog).getByRole("button", { name: "Add comment" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies")[0]?.body).toEqual({ post_id: "p_1", kind: "note", text: "Too long" }));
    await waitFor(() => expect(version()).toMatch(/^Version 2/));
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
  const card = () => screen.findByRole("region", { name: "Claude Code asks" });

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
    await form.findByText("Can't reach the Cadenza server. Check your connection.");

    const answered = asks({ choices: undefined, status: "answered" });
    await arrives({ ...answered, replies: [reply({ question: "q_1", text: "**Monday**", delivered: false })] });

    expect(await screen.findByRole("region", { name: /^Your answer/ })).toBeTruthy();
    expect(screen.queryByRole("region", { name: /^Not sent/ })).toBeNull();
    expect(sessionStorage.getItem("cadenza.answer.q_1")).toBeNull();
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
    expect(sessionStorage.getItem("cadenza.answer.q_1")).toBeNull();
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
    fireEvent.click(within(card).getByRole("button", { name: "Ask for changes" }));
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
    sessionStorage.setItem("cadenza.answer.q_2.again", JSON.stringify({ choice: "No", failed: "1" }));
    open({ ...view, replies: [...view.replies, reply({ id: "r_3", question: "q_2", choice: "No", correction: true })] });

    const card = await screen.findByRole("region", { name: "Your answer Show annotations?" });
    expect(within(card).getByRole("button", { name: "Answer again" })).toBeTruthy();
    expect(within(card).queryByRole("form")).toBeNull();
    expect(sessionStorage.getItem("cadenza.answer.q_2.again")).toBeNull();
  });
});
