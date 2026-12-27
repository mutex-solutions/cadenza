// What someone is writing on an artifact while it changes under them: it stays with the version and question they started
// it on, and is still there when it can't be sent.
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { act, fireEvent, screen, within } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import type { ThreadView } from "@cadenza/app-transport/api";
import { wordsKey } from "@cadenza/app-state";
import { unsent } from "../../lib/unsent";
import { aQuestion, aReply, aView, fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { ArtifactScreen } from "./ArtifactScreen";

jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  return { WebView: (props: object) => React.createElement(View, { ...props, testID: "webview" }) };
});
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));
jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));

const p1 = aView().posts[0]!;
const p2 = { ...p1, id: "p2", seq: 2, title: "Second draft" };
const bar = { onBack: jest.fn() };

/** The artifact open on the phone; arrives puts another state of it on screen, as a live update does. */
async function open(view: ThreadView, server = "0.3.2", send: () => unknown = () => ({ reply: "r9" })) {
  const listeners = new Set<() => void>();
  let state = fakeSync({ t1: view }).getState();
  const sync = { ...fakeSync(), getState: () => state, subscribe: (f: () => void) => (listeners.add(f), () => void listeners.delete(f)) };
  const client = fakeClient({
    "access-requests": () => ({ requests: [] }),
    sessions: () => ({ sessions: [] }),
    answer: send,
    version: () => ({ server }),
  });
  const shell = fakeShell();
  await renderInApp(<ArtifactScreen id="t1" bar={bar} />, { client, sync: sync as unknown as ReturnType<typeof fakeSync>, shell });
  const arrives = (next: ThreadView) =>
    act(async () => {
      state = { ...state, threads: { t1: next } };
      for (const f of listeners) f();
    });
  return { client, shell, arrives };
}
const tab = (name: RegExp) => screen.getByRole("tab", { name });
const selected = (name: RegExp) => tab(name).props.accessibilityState.selected as boolean;

beforeEach(() => void jest.mocked(Clipboard.setStringAsync).mockClear());

describe("a correction half written", () => {
  const answered = aView({
    questions: [aQuestion({ post_id: "p1", status: "answered" })],
    replies: [aReply({ kind: "answer", question: "q1", choice: "Blue", text: "", delivered: true })],
  });
  const corrected = {
    ...answered,
    questions: [aQuestion({ post_id: "p1", status: "answered", choices: undefined })],
    replies: [
      aReply({ kind: "answer", question: "q1", text: "Mon", delivered: true }),
      aReply({ id: "r2", kind: "answer", question: "q1", correction: true, text: "Tue", delivered: true }),
    ],
  };
  it("keeps an edited correction that now repeats the current answer", async () => {
    await open(corrected, undefined, () => Promise.reject(new PlainError("connection reset")));
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    await fireEvent.changeText(screen.getByTestId("answer-text"), "Tuesday");
    await fireEvent.press(screen.getByTestId("answer-send"));
    expect(await screen.findByText("Connection reset.")).toBeTruthy();
    expect(unsent.read("src1", wordsKey.again("q1")).failed).toBe("1");
    await fireEvent.changeText(screen.getByTestId("answer-text"), "Tue");
    expect(screen.getByTestId("answer-text").props.value).toBe("Tue");
    expect(unsent.read("src1", wordsKey.again("q1")).failed).toBeUndefined();
  });
  it("keeps a choice picked after a failed correction", async () => {
    const key = wordsKey.again("q1");
    unsent.keep("src1", key, { choice: "Red", failed: "1" });
    await open({
      ...answered,
      replies: [
        aReply({ kind: "answer", question: "q1", choice: "Red", text: "", delivered: true }),
        aReply({ id: "r2", kind: "answer", question: "q1", choice: "Blue", text: "", correction: true, delivered: true }),
      ],
    });
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    await fireEvent.press(screen.getByRole("radio", { name: "2. Blue" }));
    expect(unsent.read("src1", key)).toEqual({ choice: "Blue", failed: undefined });
  });
  it("keeps a part picked after a failed correction", async () => {
    const key = wordsKey.again("q1");
    const file = { sha256: "s", size: 3, type: "image/webp", name: "shot.webp" };
    unsent.keep("src1", key, { text: "Crop it", failed: "1" });
    await open({
      ...answered,
      posts: [{ ...p1, attachments: [{ index: 0, file }] }],
      questions: [aQuestion({ post_id: "p1", status: "answered", review: true, choices: undefined })],
      replies: [
        aReply({ kind: "answer", question: "q1", verdict: "approve", delivered: true }),
        aReply({
          id: "r2",
          kind: "answer",
          question: "q1",
          verdict: "request_changes",
          text: "Crop it",
          spot: { attachment: 0 },
          correction: true,
          delivered: true,
        }),
      ],
    });
    await fireEvent.press(screen.getByRole("button", { name: "shot.webp" }));
    expect(unsent.read("src1", key)).toEqual({ text: "Crop it", part: "0", failed: undefined });
  });
  it("does not reopen a correction already picked up after losing the response", async () => {
    unsent.keep("src1", wordsKey.again("q1"), { note: "Tue", failed: "1" });
    await open(corrected);
    expect(screen.getByRole("button", { name: "Answer again" })).toBeTruthy();
    expect(screen.queryByTestId("answer-sheet")).toBeNull();
    expect(unsent.read("src1", wordsKey.again("q1"))).toEqual({});
  });
  it("holds its version on screen, and is there again when you come back to it", async () => {
    const s = await open(answered);
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await fireEvent.changeText(screen.getByTestId("answer-text"), "Darker");
    await fireEvent.press(screen.getByTestId("sheet-close"));
    await s.arrives({ ...answered, posts: [p1, p2] });
    expect(selected(/Version 1/)).toBe(true);
    await fireEvent.press(tab(/Version 2/));
    await fireEvent.press(tab(/Version 1/));
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    expect(screen.getByTestId("answer-text").props.value).toBe("Darker");
    await fireEvent.press(screen.getByTestId("answer-send"));
    expect(s.client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { choice: "Red", text: "Darker", again: true } });
  });
  it("of a review is kept to copy when a new version makes it too late", async () => {
    const review = {
      ...answered,
      questions: [aQuestion({ post_id: "p1", status: "answered", review: true, choices: undefined })],
      replies: [aReply({ kind: "answer", question: "q1", verdict: "approve", text: "", delivered: true })],
    };
    const s = await open(review);
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    await fireEvent.press(screen.getByTestId("ask-changes"));
    await fireEvent.changeText(screen.getByTestId("ask-note"), "Not yet");
    await s.arrives({ ...review, posts: [p1, p2] });
    const card = within(screen.getByTestId("unsent-card"));
    expect(card.getByText("A new version arrived before you sent this. Your text is still here to copy.")).toBeTruthy();
    await fireEvent.press(card.getByRole("button", { name: "Copy" }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith("Not yet");
    await fireEvent.press(card.getByRole("button", { name: "Discard" }));
    expect(screen.queryByTestId("unsent-card")).toBeNull();
    expect(selected(/Version 2/)).toBe(true);
  });
});

describe("an answer half written", () => {
  it("clears the draft after a lost response when the matching reply arrived first", async () => {
    const asked = aView({ questions: [aQuestion({ post_id: "p1" })] });
    const s = await open(asked, undefined, async () => {
      await s.arrives({
        ...asked,
        posts: [p1, p2],
        questions: [aQuestion({ post_id: "p1", status: "answered" })],
        replies: [aReply({ kind: "answer", question: "q1", choice: "Red", text: "" })],
      });
      throw new PlainError("connection reset");
    });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await fireEvent.press(screen.getByTestId("send-answer"));
    expect(screen.queryByTestId("unsent-card")).toBeNull();
    expect(unsent.read("src1", wordsKey.answer("q1"))).toEqual({});
    expect(selected(/Version 2/)).toBe(true);
  });
  it("is kept to copy when the question is answered somewhere else", async () => {
    const asked = aView({ questions: [aQuestion({ post_id: "p1" })] });
    const s = await open(asked);
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await s.arrives({
      ...asked,
      questions: [aQuestion({ post_id: "p1", status: "answered" })],
      replies: [aReply({ kind: "answer", question: "q1", choice: "Blue", text: "", delivered: false })],
    });
    expect(within(screen.getByTestId("unsent-card")).getByText("Red")).toBeTruthy();
    expect(within(screen.getByTestId("unsent-card")).getByText("Which colour?")).toBeTruthy();
  });
  it("doesn't hold the version once it is sent", async () => {
    const asked = aView({ questions: [aQuestion({ post_id: "p1" })] });
    const s = await open(asked);
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await fireEvent.press(screen.getByTestId("send-answer"));
    await s.arrives({ ...asked, posts: [p1, p2] });
    expect(selected(/Version 2/)).toBe(true);
  });
});

it("a request for changes names the part in its words on a server that would drop it", async () => {
  const file = { sha256: "s", size: 3, type: "image/webp", name: "shot.webp" };
  const review = aQuestion({ review: true, choices: undefined, post_id: "p1" });
  const s = await open(aView({ posts: [{ ...p1, attachments: [{ index: 0, file }] }], questions: [review] }), "0.3.1");
  await fireEvent.press(screen.getByTestId("ask-changes"));
  await fireEvent.press(screen.getByRole("button", { name: "shot.webp" }));
  await fireEvent.changeText(screen.getByTestId("ask-note"), "Crop it");
  await fireEvent.press(screen.getByRole("button", { name: "Send" }));
  expect(s.client.call).toHaveBeenCalledWith("answer", {
    params: { id: "q1" },
    body: { verdict: "request_changes", text: "On shot.webp: Crop it", post_id: "p1" },
  });
});

it("a send that fails after the person signed out brings none of the words back", async () => {
  const written: unknown[] = [];
  await open(aView({ questions: [aQuestion({ post_id: "p1", choices: undefined })] }), undefined, () => {
    written.push(unsent.read("src1", wordsKey.answer("q1")).note);
    unsent.forget("src1");
    throw new PlainError("connection reset");
  });
  await fireEvent.press(screen.getByTestId("ask-note"));
  await fireEvent.changeText(screen.getByTestId("answer-text"), "Ana's note");
  await fireEvent.press(screen.getByTestId("answer-send"));
  expect(written).toEqual(["Ana's note"]);
  expect(unsent.read("src1", wordsKey.answer("q1"))).toEqual({});
});

describe("words changed while they are being sent", () => {
  it.each([
    ["fails", true],
    ["arrives", false],
  ])("stay when the send of the ones before %s", async (_name, fails) => {
    await open(aView({ questions: [aQuestion({ post_id: "p1", choices: undefined })] }), undefined, () => {
      screen.getByTestId("answer-text").props.onChangeText("next");
      if (fails) throw new PlainError("connection reset");
      return { reply: "r9" };
    });
    await fireEvent.press(screen.getByTestId("ask-note"));
    await fireEvent.changeText(screen.getByTestId("answer-text"), "sent");
    await fireEvent.press(screen.getByTestId("answer-send"));
    const left = unsent.read("src1", wordsKey.answer("q1"));
    expect(left.note).toBe("next");
    expect(left.sending).toBeUndefined();
    void unsent.forget("src1");
  });
});

it("an answer that was on its way when the app closed says that it was not sent, until it is changed", async () => {
  unsent.keep("src1", wordsKey.answer("q1"), { note: "Monday", failed: "1" });
  await open(aView({ questions: [aQuestion({ post_id: "p1", choices: undefined })] }));
  expect(screen.getByText("Not sent yet. Your text is still here to send.")).toBeTruthy();
  await fireEvent.press(screen.getByTestId("ask-note"));
  await fireEvent.changeText(screen.getByTestId("answer-text"), "Tuesday");
  expect(screen.queryByText(/^Not sent yet/)).toBeNull();
  void unsent.forget("src1");
});

describe("the server", () => {
  it("hears that words wait here, and that they are gone, never the words", async () => {
    const { client } = await open(aView({ questions: [aQuestion({ post_id: "p1" })] }));
    const told = () => client.call.mock.calls.filter(([name]) => name === "artifact-unsent").map(([, opts]) => opts);
    client.call.mockImplementation(async () => ({}));
    expect(told()).toEqual([]);
    const keep = (text: string) => act(async () => unsent.keep("src1", wordsKey.answer("q1"), { note: text }));
    await keep("until Monday");
    expect(told()).toEqual([{ params: { id: "t1" }, body: { unsent: true } }]);
    await keep("");
    expect(told()[1]).toEqual({ params: { id: "t1" }, body: { unsent: false } });
  });
});
