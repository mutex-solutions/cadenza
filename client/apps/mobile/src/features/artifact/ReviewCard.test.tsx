import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { fireEvent, screen } from "@testing-library/react-native";
import { wordsKey } from "@cadenza/app-state";
import type { QuestionView } from "@cadenza/app-transport/api";
import { aQuestion, fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { colorsFor } from "../../lib/palette";
import { unsent } from "../../lib/unsent";
import { screenReaderOn } from "../../test/reader";
import { tap, withClock } from "../../test/tap";
import type { Questions } from "./questions/useQuestions";
import { StyleSheet, type TextStyle } from "react-native";
import { textAt } from "../../test/textSize";
import { ReviewCard } from "./ReviewCard";

function setup(q: QuestionView, fail = false, latestPostId?: string) {
  const client = fakeClient({
    answer: () => {
      if (fail) throw new PlainError("Already answered");
      return { reply: "r9" };
    },
    "reply-take-back": () => ({}),
    dismiss: () => ({}),
    version: () => ({ server: "0.3.2" }),
  });
  const shell = fakeShell();
  const onDone = jest.fn();
  return { client, shell, onDone, ui: <ReviewCard threadId="t1" q={q} agent="codex" onDone={onDone} latestPostId={latestPostId} /> };
}

describe("ReviewCard", () => {
  it.each([
    [1.94, false],
    [3.12, true],
  ])("with text at %s the time under the heading, which has the whole line: %s", async (size, under) => {
    textAt(size);
    const s = setup(aQuestion({ review: true, choices: undefined, created_at: Date.now() }));
    await renderInApp(s.ui, s);
    const styleOf = (el: { props: { style?: unknown } } | null) => StyleSheet.flatten(el!.props.style as TextStyle) ?? {};
    expect(styleOf(screen.getByText("Codex wants your OK").parent).flexWrap).toBe(under ? "wrap" : undefined);
    expect(styleOf(screen.getByText("just now")).flexBasis).toBe(under ? "100%" : undefined);
    textAt(2);
  });
  it("moves a screen reader to What should change? when Request changes opens it", async () => {
    const reader = screenReaderOn();
    const s = setup(aQuestion({ review: true, choices: undefined }));
    await renderInApp(s.ui, s);
    expect(await reader.focused()).toEqual([]);
    await fireEvent.press(screen.getByTestId("ask-changes"));
    expect(await reader.focused()).toEqual(["What should change?"]);
    expect(screen.getByTestId("ask-note")).toHaveStyle({ borderColor: colorsFor("light", null).colors.edge });
    // Writing doesn't move it again.
    await fireEvent.changeText(screen.getByTestId("ask-note"), "Shorter");
    expect(await reader.focused()).toHaveLength(1);
    reader.off();
  });
  it("leaves a screen reader where it is when the field is open from the start, with words you kept", async () => {
    const reader = screenReaderOn();
    const q = aQuestion({ review: true, choices: undefined });
    unsent.keep("src1", wordsKey.changes(q.id), { text: "Shorter" });
    const s = setup(q);
    await renderInApp(s.ui, s);
    expect(screen.getByTestId("ask-note")).toBeTruthy();
    expect(await reader.focused()).toEqual([]);
    reader.off();
  });
  it("ties What should change? to its field, in a colour that shows on the card", async () => {
    const s = setup(aQuestion({ review: true, choices: undefined }));
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByTestId("ask-changes"));
    const label = screen.getByText("What should change?", { includeHiddenElements: true });
    expect(label.props.nativeID).toBeTruthy();
    expect(screen.getByTestId("ask-note").props.accessibilityLabelledBy).toBe(label.props.nativeID);
    expect(label).toHaveStyle({ color: colorsFor("light", null).colors.mutedOnFill });
  });
  it("points a request for changes at a part of the version", async () => {
    const q = aQuestion({ review: true, choices: undefined, post_id: "p1" });
    const s = setup(q);
    const data = { slots: [{ name: "sum", label: "Summary" }] };
    const posts = [{ id: "p1", seq: 1, title: "x", created_at: 0, attachments: [{ index: 0, template: "x", data }] }];
    await renderInApp(<ReviewCard threadId="t1" q={q} agent="codex" onDone={s.onDone} posts={posts} />, s);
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
  it("a double tap on Request changes doesn't send what waits: the button that takes its place needs a later tap", async () => {
    const sendAll = jest.fn(async () => true);
    const questions = {
      waiting: 1,
      canQueue: true,
      held: "",
      sends: "",
      comments: [],
      errors: {},
      pressed: jest.fn(),
      sendAll,
    } as unknown as Questions;
    const s = setup(aQuestion({ review: true, choices: undefined }));
    await withClock(async (later) => {
      await renderInApp(
        <ReviewCard
          threadId="t1"
          q={aQuestion({ review: true, choices: undefined })}
          agent="codex"
          onDone={s.onDone}
          questions={questions}
        />,
        s,
      );
      later(5000);
      await tap(screen.getByTestId("ask-changes"));
      later(300);
      await tap(screen.getByRole("button", { name: "Send" }));
      expect(sendAll).not.toHaveBeenCalled();
      later(200);
      await tap(screen.getByRole("button", { name: "Send" }));
      expect(sendAll).toHaveBeenCalledTimes(1);
    });
  });
  it("shows the error when the answer fails", async () => {
    const s = setup(aQuestion({ review: true, choices: undefined }), true);
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByTestId("approve"));
    expect((await screen.findByText("Already answered.")).props.accessibilityLiveRegion).toBe("polite");
    expect(s.onDone).not.toHaveBeenCalled();
  });
  it("a review asks for an OK: Approve sends the approve verdict", async () => {
    const s = setup(aQuestion({ review: true, choices: undefined }));
    await renderInApp(s.ui, s);
    expect(screen.getByText(/Codex wants your OK/)).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.queryByTestId("ask-note")).toBeNull();
    const action = screen.getByRole("button", { name: "Request changes" });
    expect(action).toHaveStyle({ flexGrow: 1 });
    expect(action.parent).toHaveStyle({ flexWrap: "wrap" });
    expect(screen.getByRole("button", { name: "Request changes" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(s.client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { verdict: "approve" } });
    const [said, undo] = s.shell.toast.mock.calls[0]!;
    expect(said).toBe("Approved. Sent to Codex");
    undo?.();
    await Promise.resolve();
    expect(s.client.call).toHaveBeenCalledWith("reply-take-back", { params: { id: "r9" } });
  });
  it("a review's Request changes needs a note before Send", async () => {
    const s = setup(aQuestion({ review: true }));
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Request changes" }));
    const send = screen.getByRole("button", { name: "Send" });
    expect(send.props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("What should change?"), "Bigger buttons");
    await fireEvent.press(screen.getByRole("button", { name: "Send" }));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "request_changes", text: "Bigger buttons" },
    });
    expect(s.shell.toast.mock.calls[0]![0]).toBe("Changes requested");
  });
  it("sends the reviewed round with the review verdict", async () => {
    const s = setup(aQuestion({ review: true, choices: undefined, post_id: "p1" }), false, "p1");
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "approve", post_id: "p1" },
    });
    await fireEvent.press(screen.getByRole("button", { name: "Request changes" }));
    await fireEvent.changeText(screen.getByLabelText("What should change?"), "Tighter copy");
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
    expect(screen.getByText(/A newer version arrived/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Request changes" }).props.accessibilityState.disabled).toBe(true);
    expect(screen.getByRole("button", { name: "Approve" }).props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(s.client.call).not.toHaveBeenCalledWith("answer", expect.anything());
    await fireEvent.press(screen.getByRole("button", { name: "Dismiss" }));
    expect(s.client.call).toHaveBeenCalledWith("dismiss", { params: { id: "q1" } });
    expect(s.onDone).toHaveBeenCalled();
  });
});
