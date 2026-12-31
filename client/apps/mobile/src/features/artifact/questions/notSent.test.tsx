// The line that says a Send may not have gone stays until the words are sent or changed, also once the server is back.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, within } from "@testing-library/react-native";
import { AppState } from "react-native";
import { questionWords } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { QuestionView, ThreadView } from "@cadenza/app-transport/api";
import { unsent } from "../../../lib/unsent";
import { aQuestion, aReply, aView } from "../../../test/artifact";
import { openArtifact, pageSays } from "../../../test/openArtifact";

jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  function WebView(props: { ref?: unknown }) {
    React.useImperativeHandle(props.ref as never, () => ({ injectJavaScript: () => undefined }));
    return React.createElement(View, { ...props, ref: undefined, testID: "webview" });
  }
  return { WebView };
});
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));
beforeEach(() => void jest.mocked(AppState.addEventListener).mockClear());
afterEach(() => void jest.useRealTimers());

const never = () => new ApiError("offline", "No connection to the server. Nothing was sent.", 0, undefined, undefined, { neverSent: true });
const lost = () => new ApiError("offline", "The server didn't respond, so this may have gone through.", 0);
const NEVER = /Nothing was sent/;
const LOST = /may have gone through/;

const ask = (id: string, over: Partial<QuestionView> = {}) =>
  aQuestion({ id, post_id: "p1", waiting: false, text_html: `<p>${id}?</p>`, ...over });
const p1 = { ...aView().posts[0]!, attachments: [{ index: 0, template: "x", data: { slots: [{ name: "goal", label: "Goal" }] } }] };
const asking = (questions: QuestionView[], over: Partial<ThreadView> = {}) => aView({ posts: [p1], questions, ...over });
const press = (id: string) => fireEvent.press(screen.getByTestId(id));
const lines = (line: RegExp) => screen.queryAllByText(line).length;
type Opened = Awaited<ReturnType<typeof openArtifact>>;

/** The server is away for so long, and answers again. */
async function backAfter(s: Opened, ms: number) {
  await s.becomes({ connection: "offline" });
  jest.useFakeTimers();
  await act(async () => jest.advanceTimersByTime(ms));
  jest.useRealTimers();
  await s.becomes({ connection: "live" });
}
/** The app goes behind another one and comes back in front. */
async function behindAndBack(s: Opened) {
  const heard = jest.mocked(AppState.addEventListener).mock.calls.filter(([kind]) => kind === "change");
  expect(heard.length).toBeGreaterThan(0);
  const now = (state: "background" | "active") => act(async () => heard.forEach(([, f]) => (f as (s: string) => void)(state)));
  await now("background");
  await s.becomes({ connection: "connecting" });
  await now("active");
  await s.becomes({ connection: "live" });
}

const errors = [
  ["nothing was sent", never, NEVER],
  ["it may have gone through", lost, LOST],
] as const;

describe.each(errors)("an answer of which the line says that %s", (_, error, line) => {
  const fails = async () => {
    const s = await openArtifact(asking([ask("a"), ask("b")]), { answer: () => Promise.reject(error()) });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("send-answer");
    expect(lines(line)).toBe(1);
    return s;
  };

  it.each([1_000, 60_000])("keeps it when the server is back after %i ms, and sends nothing by itself", async (ms) => {
    const s = await fails();
    await backAfter(s, ms);
    await behindAndBack(s);
    expect(lines(line)).toBe(1);
    expect(s.sent("answer")).toHaveLength(1);
    expect(unsent.read("src1", "a").choice).toBe("Red");
  });

  it.each([2, 30])("sends nothing by itself in %i minutes while the feed goes on, and once at the next Send", async (minutes) => {
    const s = await fails();
    jest.useFakeTimers();
    await act(async () => jest.advanceTimersByTimeAsync(minutes * 60_000));
    jest.useRealTimers();
    expect(s.sent("answer")).toHaveLength(1);
    expect(unsent.read("src1", "a").choice).toBe("Red");
    s.client.call.mockImplementation(async () => ({ reply: "r9" }));
    await press("send-answer");
    expect(s.sent("answer")).toHaveLength(2);
    expect(unsent.read("src1", "a")).toEqual({});
  });

  it("loses it when the words change, and when they are sent again", async () => {
    const s = await fails();
    await s.becomes({ connection: "live" });
    await fireEvent.press(screen.getByRole("radio", { name: "2. Blue" }));
    expect(lines(line)).toBe(0);
    await press("send-answer");
    expect(lines(line)).toBe(1);
    s.client.call.mockImplementation(async () => ({ reply: "r9" }));
    await press("send-answer");
    expect(lines(line)).toBe(0);
  });

  it("shows the answer another device gave, and no line", async () => {
    const s = await fails();
    const reply = aReply({ id: "r1", kind: "answer", question: "a", choice: "Blue", text: "" });
    await s.arrives(asking([ask("a", { status: "answered" }), ask("b")], { replies: [reply] }));
    expect(screen.getAllByText(/You answered Blue/).length).toBeGreaterThan(0);
    expect(lines(line)).toBe(0);
  });

  it("keeps it in the sheet, until you write there", async () => {
    const s = await fails();
    await press("ask-note");
    await s.becomes({ connection: "offline" });
    await s.becomes({ connection: "live" });
    expect(within(screen.getByTestId("answer-sheet")).getAllByText(line)).toHaveLength(1);
    await fireEvent.changeText(screen.getByTestId("answer-text"), "Because");
    expect(lines(line)).toBe(0);
  });
});

it("says nothing beside the given answer when the failure comes after it", async () => {
  let fail: (e: Error) => void = () => undefined;
  const s = await openArtifact(asking([ask("a")]), { answer: () => new Promise((_, no) => (fail = no)) });
  await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
  await press("send-answer");
  const reply = aReply({ id: "r1", kind: "answer", question: "a", choice: "Red", text: "" });
  await s.arrives(asking([ask("a", { status: "answered" })], { replies: [reply] }));
  await act(async () => fail(lost()));
  expect(lines(LOST)).toBe(0);
});

describe("Send all", () => {
  const line = () => screen.queryAllByText(questionWords.maybeSent).length;
  const fails = async () => {
    const s = await openArtifact(asking([ask("a")]), { "send-answers": () => Promise.reject(lost()) });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("question-queue");
    await press("question-send-all");
    expect(line()).toBe(1);
    return s;
  };

  it("keeps its line when the server is back, until what waits is changed", async () => {
    const s = await fails();
    await backAfter(s, 1_000);
    expect(line()).toBe(1);
    await press("question-change");
    await fireEvent.press(screen.getByRole("radio", { name: "2. Blue" }));
    await press("question-queue");
    expect(line()).toBe(0);
  });

  it("loses it once another device answered", async () => {
    const s = await fails();
    const reply = aReply({ id: "r1", kind: "answer", question: "a", choice: "Blue", text: "" });
    await s.arrives(asking([ask("a", { status: "answered" })], { replies: [reply] }));
    expect(line()).toBe(0);
  });
});

describe.each(errors)("a comment of which the line says that %s", (_, error, line) => {
  const review = aQuestion({ id: "ok", review: true, choices: undefined, post_id: "p1" });

  it.each([1_000, 60_000])("on a part keeps it after %i ms until its words change", async (ms) => {
    const s = await openArtifact(asking([review]), { "add-reply": () => Promise.reject(error()) });
    await pageSays({ type: "ready" });
    await press("review-comment");
    await pageSays({ type: "spot", postId: "p1", spot: { attachment: 0, block: "goal" } });
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
    await press("comment-send");
    expect(lines(line)).toBe(1);
    await backAfter(s, ms);
    await behindAndBack(s);
    expect(lines(line)).toBe(1);
    expect(s.sent("add-reply")).toHaveLength(1);
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter!");
    expect(lines(line)).toBe(0);
  });

  it("on the version keeps it until its words change", async () => {
    const s = await openArtifact(asking([]), { "add-reply": () => Promise.reject(error()) });
    await press("artifact-more");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Reply" }));
    await fireEvent.changeText(screen.getByTestId("reply-note"), "Shorter");
    await fireEvent.press(screen.getByRole("button", { name: "Send note" }));
    expect(lines(line)).toBe(1);
    await backAfter(s, 1_000);
    expect(lines(line)).toBe(1);
    await fireEvent.changeText(screen.getByTestId("reply-note"), "Shorter!");
    expect(lines(line)).toBe(0);
  });

  it("is the same for Approve and for what should change", async () => {
    const s = await openArtifact(asking([review]), { answer: () => Promise.reject(error()) });
    await press("approve");
    expect(lines(line)).toBe(1);
    await backAfter(s, 1_000);
    expect(lines(line)).toBe(1);
    await press("ask-changes");
    await fireEvent.changeText(screen.getByTestId("ask-note"), "Shorter");
    expect(lines(line)).toBe(0);
  });
});
