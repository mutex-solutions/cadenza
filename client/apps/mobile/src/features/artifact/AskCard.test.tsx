import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import type { QuestionView } from "@cadenza/app-transport/api";
import { aQuestion, fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { AskCard } from "./AskCard";

function setup(q: QuestionView, fail = false, latestPostId?: string) {
  const client = fakeClient({
    answer: () => {
      if (fail) throw new Error("Already answered");
      return { reply: "r9" };
    },
    "reply-take-back": () => ({}),
    dismiss: () => ({}),
    version: () => ({ server: "0.3.2" }),
  });
  const shell = fakeShell();
  const onDone = jest.fn();
  return { client, shell, onDone, ui: <AskCard q={q} agent="codex" onDone={onDone} latestPostId={latestPostId} /> };
}

describe("AskCard", () => {
  it("shows who asks, the question as text and the choices as radios", async () => {
    const s = setup(aQuestion());
    await renderInApp(s.ui, s);
    expect(screen.getByText(/Codex asks/)).toBeTruthy();
    expect(screen.getByText("Which colour?")).toBeTruthy();
    expect(screen.getByRole("radio", { name: "1. Red" }).props.accessibilityState).toEqual({ checked: false });
    expect(screen.getByRole("radio", { name: "2. Blue" })).toBeTruthy();
    expect(screen.queryByLabelText("Note, optional")).toBeNull();
    expect(screen.getByText("Optional")).toBeTruthy();
  });
  it("Send is off until a choice or a note, and a second tap on a choice clears it", async () => {
    const s = setup(aQuestion());
    await renderInApp(s.ui, s);
    const send = () => screen.getByTestId("send-answer");
    expect(send().props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(screen.getByRole("radio", { name: "2. Blue" }));
    expect(screen.getByRole("radio", { name: "2. Blue" }).props.accessibilityState).toEqual({ checked: true });
    expect(send().props.accessibilityState.disabled).toBe(false);
    await fireEvent.press(screen.getByRole("radio", { name: "2. Blue" }));
    expect(send().props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("Note, optional"), "   ");
    expect(send().props.accessibilityState.disabled).toBe(true);
  });
  it("asks for an answer, not an optional note, when there are no choices", async () => {
    const s = setup(aQuestion({ choices: undefined }));
    await renderInApp(s.ui, s);
    expect(screen.getByPlaceholderText("Your answer")).toBeTruthy();
    expect(screen.queryByText("Optional")).toBeNull();
    await fireEvent.changeText(screen.getByLabelText("Your answer"), "Teal");
    await fireEvent.press(screen.getByTestId("send-answer"));
    expect(s.client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { choice: undefined, text: "Teal" } });
  });

  it("points a request for changes at a part of the version", async () => {
    const q = aQuestion({ review: true, choices: undefined, post_id: "p1" });
    const s = setup(q);
    const data = { slots: [{ name: "sum", label: "Summary" }] };
    const posts = [{ id: "p1", seq: 1, title: "x", created_at: 0, attachments: [{ index: 0, template: "x", data }] }];
    await renderInApp(<AskCard q={q} agent="codex" onDone={s.onDone} posts={posts} />, s);
    expect(screen.queryByRole("button", { name: "Summary" })).toBeNull();
    await fireEvent.press(screen.getByTestId("ask-changes"));
    await fireEvent.press(screen.getByRole("button", { name: "Summary" }));
    await fireEvent.changeText(screen.getByTestId("ask-note"), "Shorter");
    await fireEvent.press(screen.getByRole("button", { name: "Send" }));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "request_changes", text: "Shorter", post_id: "p1", spot: { attachment: 0, block: "sum" } },
    });
  });
  it("answers with the choice and trimmed note, then offers to take it back", async () => {
    const s = setup(aQuestion());
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await fireEvent.changeText(screen.getByLabelText("Note, optional"), "  darker please ");
    await fireEvent.press(screen.getByTestId("send-answer"));
    expect(s.client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { choice: "Red", text: "darker please" } });
    expect(s.onDone).toHaveBeenCalledTimes(1);
    const [msg, undo] = s.shell.toast.mock.calls[0]!;
    expect(msg).toBe("Answer sent");
    undo?.();
    await Promise.resolve();
    expect(s.client.call).toHaveBeenCalledWith("reply-take-back", { params: { id: "r9" } });
  });
  it("shows the error when the answer fails", async () => {
    const s = setup(aQuestion(), true);
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await fireEvent.press(screen.getByTestId("send-answer"));
    expect(await screen.findByText("Already answered.")).toBeTruthy();
    expect(s.onDone).not.toHaveBeenCalled();
  });
  it("a review asks for an OK: Approve sends the approve verdict", async () => {
    const s = setup(aQuestion({ review: true, choices: undefined }));
    await renderInApp(s.ui, s);
    expect(screen.getByText(/Codex wants your OK/)).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.queryByTestId("ask-note")).toBeNull();
    const action = screen.getByRole("button", { name: "Ask for changes" });
    expect(action).toHaveStyle({ flexGrow: 1 });
    expect(action.parent).toHaveStyle({ flexWrap: "wrap" });
    expect(screen.getByRole("button", { name: "Ask for changes" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(s.client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { verdict: "approve" } });
    expect(s.shell.toast.mock.calls[0]![0]).toBe("Approved. Sent to Codex");
  });
  it("a review's Ask for changes needs a note before Send", async () => {
    const s = setup(aQuestion({ review: true }));
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Ask for changes" }));
    const send = screen.getByRole("button", { name: "Send" });
    expect(send.props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("What should change"), "Bigger buttons");
    await fireEvent.press(screen.getByRole("button", { name: "Send" }));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "request_changes", text: "Bigger buttons" },
    });
    expect(s.shell.toast.mock.calls[0]![0]).toBe("Asked for changes");
  });
  it("sends the reviewed round with the review verdict", async () => {
    const s = setup(aQuestion({ review: true, choices: undefined, post_id: "p1" }), false, "p1");
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "approve", post_id: "p1" },
    });
    await fireEvent.press(screen.getByRole("button", { name: "Ask for changes" }));
    await fireEvent.changeText(screen.getByLabelText("What should change"), "Tighter copy");
    await fireEvent.press(screen.getByRole("button", { name: "Send" }));
    expect(s.client.call).toHaveBeenLastCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "request_changes", text: "Tighter copy", post_id: "p1" },
    });
  });
  it("uses the latest post as the round for a review question with no post id", async () => {
    const s = setup(aQuestion({ review: true, choices: undefined }), false, "p1");
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "approve", post_id: "p1" },
    });
  });
  it("disables stale verdicts and says a new version arrived when the review is for an older version", async () => {
    const s = setup(aQuestion({ review: true, choices: undefined, post_id: "p1" }), false, "p2");
    await renderInApp(s.ui, s);
    expect(screen.getByText(/A new version arrived/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Ask for changes" }).props.accessibilityState.disabled).toBe(true);
    expect(screen.getByRole("button", { name: "Approve" }).props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(s.client.call).not.toHaveBeenCalledWith("answer", expect.anything());
    await fireEvent.press(screen.getByRole("button", { name: "Dismiss" }));
    expect(s.client.call).toHaveBeenCalledWith("dismiss", { params: { id: "q1" } });
    expect(s.onDone).toHaveBeenCalled();
  });
});
