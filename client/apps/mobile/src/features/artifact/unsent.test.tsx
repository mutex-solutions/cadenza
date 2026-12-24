// What someone is writing on an artifact while it changes under them: it stays with the version and question they started
// it on, and is still there when it can't be sent.
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, within } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import type { ThreadView } from "@cadenza/app-transport/api";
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
async function open(view: ThreadView, server = "0.3.2") {
  const listeners = new Set<() => void>();
  let state = fakeSync({ t1: view }).getState();
  const sync = { ...fakeSync(), getState: () => state, subscribe: (f: () => void) => (listeners.add(f), () => void listeners.delete(f)) };
  const client = fakeClient({
    "access-requests": () => ({ requests: [] }),
    sessions: () => ({ sessions: [] }),
    answer: () => ({ reply: "r9" }),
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
  it("holds its version on screen, and is open again when you come back to it", async () => {
    const s = await open(answered);
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await fireEvent.changeText(screen.getByTestId("ask-note"), "Darker");
    await s.arrives({ ...answered, posts: [p1, p2] });
    expect(selected(/Version 1/)).toBe(true);
    await fireEvent.press(tab(/Version 2/));
    expect(screen.queryByTestId("ask-note")).toBeNull();
    await fireEvent.press(tab(/Version 1/));
    expect(screen.getByTestId("ask-note").props.value).toBe("Darker");
    await fireEvent.press(screen.getByTestId("send-answer"));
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
    expect(card.getByText("A new version arrived before you sent this. Your words are still here to copy.")).toBeTruthy();
    await fireEvent.press(card.getByRole("button", { name: "Copy" }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith("Not yet");
    await fireEvent.press(card.getByRole("button", { name: "Discard" }));
    expect(screen.queryByTestId("unsent-card")).toBeNull();
    expect(selected(/Version 2/)).toBe(true);
  });
});

describe("an answer half written", () => {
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
