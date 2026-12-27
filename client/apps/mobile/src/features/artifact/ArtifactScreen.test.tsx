import { renderTrace } from "../../test/renderTrace";
import { describe, expect, it, jest } from "@jest/globals";
import type { ReactElement } from "react";
import { AppState, BackHandler, StyleSheet } from "react-native";
import { act, fireEvent, screen, within } from "@testing-library/react-native";
import { RecentStore } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import {
  aQuestion,
  aReply,
  aSession,
  aThread,
  aView,
  anAccessRequest,
  fakeClient,
  fakeShell,
  fakeSync,
  inApp,
  renderInApp,
} from "../../test/artifact";
import type { AppContextValue } from "../../context";
import { shareFile } from "../../native/shareFile";
import { screenReaderOn } from "../../test/reader";
import { EDGE_SWIPE_WIDE_WIDTH } from "../../ui/EdgeSwipe";
import { pageSays as viewerSays } from "../../test/openArtifact";
import { ArtifactScreen } from "./ArtifactScreen";
import { screenReaderProblems } from "../../test/a11y";
import { libItem } from "../../test/library";

jest.mock("../../../modules/cadenza-sideways", () => ({
  SidewaysArea: jest.requireActual<typeof import("react-native")>("react-native").View,
}));
const mockInject = jest.fn((_: string) => undefined);
jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  function WebView(props: { ref?: unknown }) {
    React.useImperativeHandle(props.ref as never, () => ({ injectJavaScript: mockInject }));
    return React.createElement(View, { ...props, ref: undefined, testID: "webview" });
  }
  return { WebView };
});

function setup(
  view: ThreadView | undefined,
  requests = [anAccessRequest(), anAccessRequest({ id: "other", artifact_id: "t2" })],
  unavailable: Record<string, ApiError> = {},
) {
  const client = fakeClient({
    "access-requests": () => ({ requests }),
    sessions: () => ({ sessions: [aSession({ id: "s1" })] }),
    answer: () => ({ reply: "r9" }),
    "reply-take-back": () => ({}),
  });
  const sync = fakeSync(view ? { t1: view } : {}, unavailable);
  return { client, sync, shell: fakeShell() };
}

type Files = AppContextValue["files"];

const bar = { onBack: jest.fn() };

jest.mock("../../native/shareFile", () => ({
  shareFile: jest.fn(async () => undefined),
  downloadToShare: jest.fn(async (_: string, name: string) => `file:///${name}`),
}));
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));
const webPage = () => (screen.getByTestId("webview").props.source as { html: string }).html;
const pageSays = (on: boolean) =>
  fireEvent(screen.getByTestId("webview"), "message", { nativeEvent: { data: JSON.stringify({ type: "fullscreen", on, k: "test-key" }) } });
const hidden = { includeHiddenElements: true };

/** Renders, then lets the viewer mount (it waits two frames) so React sees every update. */
async function show(ui: ReactElement, s: Parameters<typeof renderInApp>[1]) {
  const out = await renderInApp(ui, s);
  await act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
  return out;
}

describe("ArtifactScreen", () => {
  it("checks requests once through the first answer, read mark and reply, then follows publish decisions", async () => {
    const s = setup(undefined, []);
    const page = () => <ArtifactScreen id="t1" bar={bar} />;
    const ui = await show(page(), s);
    const read = async (view: ThreadView) => {
      s.sync.getState().threads.t1 = view;
      await ui.rerender(inApp(page(), s));
    };
    const first = aView({ thread: aThread({ unread: true }) });
    await read(first);
    await read({ ...first, thread: aThread() });
    await read(aView({ replies: [aReply()] }));
    const requests = () => s.client.call.mock.calls.filter(([name]) => name === "access-requests" || name === "publish-requests");
    expect(requests()).toHaveLength(2);
    await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear({ kind: "publish.decided", thread: "t1", seq: 1, at: 1 })));
    expect(requests().filter(([name]) => name === "publish-requests")).toHaveLength(2);
  });

  it("does not draw again when the phone confirms every file was saved", async () => {
    let answer!: (names: string[]) => void;
    const ready = new Promise<string[]>((done) => (answer = done));
    const s = setup(aView(), []);
    const trace = renderTrace("ArtifactScreen", () => s.client.call.mock.calls.map(([name]) => name));
    await show(trace.wrap(<ArtifactScreen id="t1" bar={bar} />), { ...s, files: { notKept: () => ready } });
    trace.step("before file check", 5, ["version", "access-requests", "publish-requests"]);
    await act(async () => answer([]));
    trace.step("all saved", 0);
  });

  it("scrolls a long illustrated artifact and leaves it without another request", async () => {
    const view = aView();
    view.posts[0]!.summary_html = "<p>Paragraph</p>".repeat(500);
    view.posts[0]!.attachments = Array.from({ length: 20 }, (_, index) => ({
      index,
      file: { sha256: index.toString(16).padStart(64, "0"), size: 10, type: "image/png", name: `${index}.png` },
    }));
    const s = setup(view, []);
    const onBack = jest.fn();
    const trace = renderTrace("ArtifactScreen", () => [
      ...s.sync.openThread.mock.calls.map(() => "open"),
      ...s.client.call.mock.calls.map(([name]) => name),
      ...mockInject.mock.calls.map(([js]) => js.split("__cz.")[1]!.split("(")[0]!),
      ...onBack.mock.calls.map(() => "back"),
    ]);
    const opened = await show(trace.wrap(<ArtifactScreen id="t1" bar={{ onBack }} />), s);
    await viewerSays({ type: "ready" });
    await viewerSays({ type: "height", px: 40000 });
    trace.step("open illustrated", 7, [
      "open",
      "version",
      "access-requests",
      "publish-requests",
      "screen",
      "leaveFullScreen",
      "comments",
      "render",
      "cancelPick",
    ]);
    for (const y of [80, 850, 12200, 37000])
      await fireEvent.scroll(screen.getByTestId("artifact-scroll"), {
        nativeEvent: {
          contentOffset: { x: 0, y },
          layoutMeasurement: { width: 390, height: 800 },
          contentSize: { width: 390, height: 40000 },
        },
      });
    trace.step("scroll artifact", 0);
    await fireEvent.press(screen.getByTestId("back"));
    trace.step("back", 0, ["back"]);
    await opened.unmount();
    trace.step("close", 0);
  });

  it("opens the thread and shows loading until it arrives", async () => {
    const s = setup(undefined, []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(s.sync.openThread).toHaveBeenCalledWith("t1");
    expect(screen.getByText("Loading…")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("shows an error when opening fails", async () => {
    const s = setup(undefined, []);
    s.sync.openThread.mockRejectedValueOnce(new Error("Not found"));
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(await screen.findByText("Not found.")).toBeTruthy();
  });
  it("drops the error of an artifact that was gone once it is back", async () => {
    const s = setup(aView());
    s.sync.openThread.mockRejectedValue(new ApiError("not_found", "No such artifact", 404));
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(s.sync.openThread).toHaveBeenCalledWith("t1");
    expect(screen.queryByText(/No such artifact/)).toBeNull();
  });

  it("shows no error over a saved artifact when opening it can't reach the source", async () => {
    const s = setup(aView(), []);
    s.sync.openThread.mockRejectedValue(new ApiError("offline", "Can't reach the Cadenza server. Check your connection.", 0));
    await show(<ArtifactScreen id="t1" sourceName="Home" bar={bar} />, s);
    expect(s.sync.openThread).toHaveBeenCalledWith("t1");
    expect(screen.getByRole("header", { name: "Login redesign" })).toBeTruthy();
    expect(screen.queryByText(/Check your connection/)).toBeNull();
  });
  it("names an artifact that isn't saved, says so without the source, and opens it once the source is back", async () => {
    const s = setup(undefined, []);
    const libs = { libs: [{ items: [libItem("t1", { title: "Q3 plan" })] }] };
    (s.shell.sources.library as { getState: () => unknown }).getState = () => libs;
    const state = s.sync.getState() as { connection: string };
    state.connection = "offline";
    s.sync.openThread.mockRejectedValueOnce(new ApiError("offline", "Can't reach the Cadenza server. Check your connection.", 0));
    const { rerender } = await show(<ArtifactScreen id="t1" sourceName="Home" bar={bar} />, s);
    expect(await screen.findByRole("header", { name: "Q3 plan" })).toBeTruthy();
    expect(screen.getByText(/^Can't reach Home, and this isn't saved on this phone\./)).toBeTruthy();
    expect(screen.queryByText(/Check your connection/)).toBeNull();
    expect(s.sync.openThread).toHaveBeenCalledTimes(1);
    state.connection = "polling";
    await rerender(inApp(<ArtifactScreen id="t1" sourceName="Home" bar={bar} />, s));
    expect(s.sync.openThread).toHaveBeenCalledTimes(2);
  });
  it("leaves loading when a cached thread was evicted after a 404", async () => {
    const s = setup(undefined, [], { t1: new ApiError("not_found", "No such artifact", 404) });
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByText("No such artifact.")).toBeTruthy();
    expect(screen.queryByText("Loading…")).toBeNull();
  });
  it("cuts a long answered question to two lines, and opens it", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const reply = aReply({ id: "r1", question: "q1", choice: "Blue", text: "", delivered: true });
    await show(<ArtifactScreen id="t1" bar={bar} />, setup(aView({ questions: [q], replies: [reply] }), []));
    const lines = () => screen.getByTestId("asked").props.numberOfLines as number | undefined;
    const laidOut = (n: number) => fireEvent(screen.getByTestId("asked"), "textLayout", { nativeEvent: { lines: Array(n).fill({}) } });
    await laidOut(2);
    expect(screen.queryByText("Show all")).toBeNull();
    await laidOut(5);
    expect(lines()).toBe(2);
    await fireEvent.press(screen.getByText("Show all"));
    expect(lines()).toBeUndefined();
    await fireEvent.press(screen.getByText("Show less"));
    expect(lines()).toBe(2);
  });
  it("keeps your answer on the version, with what was asked, when, pickup and Change", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const reply = aReply({ id: "r1", question: "q1", choice: "Blue", text: "", delivered: false });
    const s = setup(aView({ questions: [q], replies: [reply] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByTestId("answered-card")).toBeTruthy();
    expect(screen.getByText("Which colour?")).toBeTruthy();
    expect(screen.getByText("You answered Blue")).toBeTruthy();
    expect(screen.getByText("just now · Not picked up yet")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Change your answer" }));
    expect(s.client.call).toHaveBeenCalledWith("reply-take-back", { params: { id: "r1" } });
    expect(s.shell.toast).toHaveBeenCalledWith("Taken back. Nothing was sent");
  });
  it("says the agent has your answer and offers no Change once it does", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const reply = aReply({ id: "r1", question: "q1", verdict: "approve", text: "", delivered: true });
    const s = setup(aView({ questions: [q], replies: [reply] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByText("You approved")).toBeTruthy();
    expect(screen.getByText("just now · Claude Code has it")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Change your answer" })).toBeNull();
  });
  it("answers again once the agent has your answer, as a correction", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const reply = aReply({ id: "r1", kind: "answer", question: "q1", choice: "Blue", text: "", delivered: true });
    const s = setup(aView({ questions: [q], replies: [reply] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    const sheet = within(screen.getByTestId("answer-sheet"));
    expect(sheet.getByText("Claude Code already has your answer. A new one goes as a correction.")).toBeTruthy();
    await fireEvent.press(sheet.getByRole("radio", { name: "1. Red" }));
    await fireEvent.press(sheet.getByTestId("answer-send"));
    expect(s.client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { choice: "Red", again: true } });
    expect(s.shell.toast).toHaveBeenCalledWith("Correction sent to Claude Code", expect.any(Function));
    expect(screenReaderProblems()).toEqual([]);
  });
  it("says a waiting correction is one, and that taking it back leaves the earlier answer", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const first = aReply({ id: "r1", kind: "answer", question: "q1", choice: "Blue", text: "", delivered: true });
    const fix = { ...first, id: "r2", choice: "Red", delivered: false, correction: true };
    const s = setup(aView({ questions: [q], replies: [first, fix] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByText("You answered Red")).toBeTruthy();
    expect(screen.getByText("just now · Correction · Not picked up yet")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Change your answer" }));
    expect(s.shell.toast).toHaveBeenCalledWith("Taken back. Claude Code keeps your earlier answer");
  });
  it("says a correction can't reach a session that has ended, before you type one", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const reply = aReply({ id: "r1", kind: "answer", question: "q1", choice: "Blue", text: "", delivered: true, session_ended: true });
    const s = setup(aView({ questions: [q], replies: [reply] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    expect(screen.getByText(/session has ended, so it can't get a new answer\. Add a comment instead\./)).toBeTruthy();
    expect(screen.queryByTestId("answer-text")).toBeNull();
    await fireEvent.press(screen.getByTestId("answer-done"));
    expect(screen.queryByText(/session has ended/)).toBeNull();
  });
  it("says when the session of a waiting correction has ended, and still takes it back", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const first = aReply({ id: "r1", kind: "answer", question: "q1", choice: "Blue", text: "", delivered: true, session_ended: true });
    const fix = { ...first, id: "r2", choice: "Red", delivered: false, correction: true };
    const s = setup(aView({ questions: [q], replies: [first, fix] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByText("just now · Correction · Not picked up: the agent's session has ended")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Change your answer" }));
    expect(s.client.call).toHaveBeenCalledWith("reply-take-back", { params: { id: "r2" } });
  });
  it("reads an open artifact again when the session its correction waits for is revoked or its CLI removed", async () => {
    const s = setup(aView({ replies: [aReply({ kind: "answer", question: "q1", correction: true })] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    const changed = (kind: string) => act(async () => s.sync.onChange.mock.calls.forEach(([f]) => f({ seq: 2, at: 1, kind, ref: "m1" })));
    await changed("thread.created");
    expect(s.sync.scheduleThread).not.toHaveBeenCalled();
    await changed("machine.changed");
    expect(s.sync.scheduleThread).toHaveBeenCalledWith("t1");
  });
  it("moves a screen reader to the title when it opens, not again when an agent renames it", async () => {
    const reader = screenReaderOn();
    const s = setup(aView(), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(await reader.focused()).toEqual(["Login redesign"]);
    const renamed = setup(aView({ thread: aThread({ title: "Sign-in redesign" }) }), []);
    await screen.rerender(inApp(<ArtifactScreen id="t1" bar={bar} />, renamed));
    expect(screen.getByRole("header", { name: "Sign-in redesign" })).toBeTruthy();
    expect(await reader.focused()).toHaveLength(1);
    reader.off();
  });
  it("shows where it is, its title as a header and its status", async () => {
    const s = setup(aView(), []);
    await show(<ArtifactScreen id="t1" sourceName="Home" bar={bar} />, s);
    expect(screen.getByRole("header", { name: "Login redesign" })).toBeTruthy();
    expect(screen.getByLabelText("Where this is: Home, laptop, Claude Code")).toBeTruthy();
    expect(screen.getByTestId("artifact-meta").props.children).toMatch(/ago$|just now$/);
    expect(screen.getByTestId("post-view")).toBeTruthy();
  });
  it("leaves the left of the post to the sidebar's swipe only while a hidden sidebar can be swiped in", async () => {
    const s = setup(aView(), []);
    const edge = () => screen.getByTestId("post-view").props.edge as number;
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(edge()).toBe(0);
    const beside = (shown: boolean) =>
      inApp(<ArtifactScreen id="t1" bar={{ ...bar, sidebar: { shown, toggle: jest.fn(), needsYou: 0 } }} />, s);
    await screen.rerender(beside(false));
    expect(edge()).toBe(EDGE_SWIPE_WIDE_WIDTH);
    await screen.rerender(beside(true));
    expect(edge()).toBe(0);
  });
  it("shows round tabs for several rounds, the newest chosen, and switches rounds (UP-2)", async () => {
    const v = aView();
    const two = { ...v, posts: [v.posts[0]!, { ...v.posts[0]!, id: "p2", title: "Second draft" }] };
    const s = setup(two, []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByRole("tab", { name: "Version 2 · Second draft" }).props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByTestId("artifact-meta").props.children).not.toMatch(/version/);
    await fireEvent.press(screen.getByRole("tab", { name: "Version 1 · First draft" }));
    expect(screen.getByRole("tab", { name: "Version 1 · First draft" }).props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByTestId("artifact-meta").props.children).toMatch(/^version 1 of 2/);
  });
  it("opens with the version it was asked for, and the person can go on to another", async () => {
    const v = aView();
    const s = setup({ ...v, posts: [v.posts[0]!, { ...v.posts[0]!, id: "p2", seq: 2, title: "Second draft" }] }, []);
    await show(<ArtifactScreen id="t1" at={1} bar={bar} />, s);
    expect(screen.getByTestId("artifact-meta").props.children).toMatch(/^version 1 of 2/);
    await fireEvent.press(screen.getByRole("tab", { name: "Version 2 · Second draft" }));
    expect(screen.getByTestId("artifact-meta").props.children).not.toMatch(/version/);
  });
  it("shows the done summary on a finished thread", async () => {
    const s = setup(aView({ thread: aThread({ status: "ready", summary: "Shipped the redesign" }) }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByText(/Finished: Shipped the redesign/)).toBeTruthy();
  });
  it("says an unpublished artifact is unpublished, and nothing on a published one", async () => {
    const taken = setup(aView({ thread: aThread({ kind: "canvas", unpublished: true }) }), []);
    const first = await show(<ArtifactScreen id="t1" bar={bar} />, taken);
    expect(screen.getByText(/^Unpublished\. Agents can't read it\./)).toBeTruthy();
    await first.unmount();
    await show(<ArtifactScreen id="t1" bar={bar} />, setup(aView(), []));
    expect(screen.queryByTestId("artifact-unpublished")).toBeNull();
  });
  it("gives a web page in full screen the whole artifact, and Back leaves it before the artifact", async () => {
    let back: ((e: never) => boolean | null | undefined) | undefined;
    const remove = jest.fn(() => (back = undefined));
    const listen = jest.spyOn(BackHandler, "addEventListener").mockImplementation((_, handler) => {
      back = handler;
      return { remove } as never;
    });
    const v = aView({ questions: [aQuestion()] });
    const onFullScreen = jest.fn();
    await show(<ArtifactScreen id="t1" bar={bar} onFullScreen={onFullScreen} />, setup(v, []));
    expect(back).toBeUndefined();
    const page = webPage();

    for (const leave of [() => pageSays(false), () => act(() => expect(back?.({} as never)).toBe(true))]) {
      await pageSays(true);
      expect(onFullScreen).toHaveBeenLastCalledWith(true);
      expect(screen.queryByTestId("ask-card")).toBeNull();
      expect(screen.getByTestId("artifact-bar", hidden)).toHaveStyle({ display: "none" });
      expect(screen.getByTestId("ask-card", hidden)).toBeTruthy();
      expect(screen.getByTestId("artifact-scroll").props.scrollEnabled).toBe(false);
      expect(screen.getByTestId("artifact-scroll").props.contentContainerStyle).toEqual({ flexGrow: 1 });
      expect(screenReaderProblems()).toEqual([]);

      await leave();
      expect(onFullScreen).toHaveBeenLastCalledWith(false);
      expect(back).toBeUndefined();
      expect(screen.getByTestId("ask-card")).toBeTruthy();
      expect(screen.getByTestId("artifact-bar")).not.toHaveStyle({ display: "none" });
      expect(screen.getByTestId("artifact-scroll").props.scrollEnabled).toBe(true);
      expect(webPage()).toBe(page);
    }

    await pageSays(true);
    await screen.unmount();
    expect(onFullScreen).toHaveBeenLastCalledWith(false);
    listen.mockRestore();
  });
  it("takes the words for a spot over an open picture, which stays open", async () => {
    await show(<ArtifactScreen id="t1" bar={bar} />, setup(aView(), []));
    await pageSays(true);
    const spot = { attachment: 0, x: 0.5, y: 0.5 };
    await fireEvent(screen.getByTestId("webview"), "message", {
      nativeEvent: { data: JSON.stringify({ type: "spot", postId: aView().posts[0]!.id, spot, k: "test-key" }) },
    });
    expect(screen.getByTestId("comment-text")).toBeTruthy();
    expect(screen.getByTestId("sheet-scrim", hidden)).toHaveStyle({ backgroundColor: "transparent" });
    expect(screen.getByTestId("artifact-scroll", hidden).props.scrollEnabled).toBe(false);
  });
  it("allows a long filename to break at a separator without changing its spoken name", async () => {
    const title = "pricing-prototype.html";
    const s = setup(aView({ thread: aThread({ title }) }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByRole("header", { name: title })).toHaveTextContent("pricing-\u200bprototype.html");
  });
  it("names an untitled artifact", async () => {
    const s = setup(aView({ thread: aThread({ title: "" }) }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByRole("header", { name: "Untitled" })).toBeTruthy();
  });
  it("replaces a lost viewer under the open answer without losing the words", async () => {
    const s = setup(aView({ questions: [aQuestion()] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    const old = screen.getByTestId("webview");
    await fireEvent.press(screen.getByTestId("ask-note"));
    await fireEvent.changeText(screen.getByTestId("answer-text"), "Still writing");
    await fireEvent(old, "renderProcessGone", { nativeEvent: {} });
    const page = screen.getByTestId("webview", hidden);
    expect(page === old).toBe(false);
    await fireEvent(page, "message", { nativeEvent: { data: JSON.stringify({ type: "ready", k: "test-key" }) } });
    expect(screen.getByTestId("answer-text").props.value).toBe("Still writing");
    expect(s.client.call.mock.calls.some(([name]) => name === "answer")).toBe(false);
  });
  it("sends an answer on the first tap of Send while a keyboard is up", async () => {
    const s = setup(aView({ questions: [aQuestion()] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByTestId("artifact-scroll").props.keyboardShouldPersistTaps).toBe("handled");
    await fireEvent.press(screen.getByTestId("ask-note"));
    expect(screen.getByTestId("answer-sheet-scroll").props.keyboardShouldPersistTaps).toBe("handled");
    await fireEvent.changeText(screen.getByTestId("answer-text"), "Ship it");
    await fireEvent.press(screen.getByTestId("answer-send"));
    expect(s.client.call.mock.calls.filter(([name]) => name === "answer")).toHaveLength(1);
  });
  it("shows this artifact's open access requests with the asking session", async () => {
    const s = setup(aView());
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(await screen.findAllByTestId("access-card")).toHaveLength(1);
    expect(screen.getByText("Claude Code · s1")).toBeTruthy();
  });
  it("marks an unread artifact read", async () => {
    // jest's AppState mock has no state; the app is in front here.
    const before = Object.getOwnPropertyDescriptor(AppState, "currentState")!;
    Object.defineProperty(AppState, "currentState", { value: "active", configurable: true });
    try {
      const s = setup(aView({ thread: aThread({ unread: true }) }), []);
      await show(<ArtifactScreen id="t1" bar={bar} />, s);
      expect(s.sync.markRead).toHaveBeenCalledWith("t1");
      expect(s.shell.sources.library.markSeen).toHaveBeenCalledWith("src1", "t1");
    } finally {
      Object.defineProperty(AppState, "currentState", before);
    }
  });
  it("does not repeat a refused read until fresh posts arrive", async () => {
    const before = Object.getOwnPropertyDescriptor(AppState, "currentState")!;
    Object.defineProperty(AppState, "currentState", { value: "active", configurable: true });
    try {
      const view = aView({ thread: aThread({ unread: true }) });
      const s = setup(view, []);
      const { rerender } = await show(<ArtifactScreen id="t1" bar={bar} />, s);
      const update = (next: ThreadView) => {
        s.sync.getState().threads.t1 = next;
        return rerender(inApp(<ArtifactScreen id="t1" bar={bar} />, s));
      };
      await update({ ...view, thread: { ...view.thread, unread: false } });
      await update(view);
      expect(s.sync.markRead).toHaveBeenCalledTimes(1);
      await update({ ...view, posts: [...view.posts] });
      expect(s.sync.markRead).toHaveBeenCalledTimes(2);
    } finally {
      Object.defineProperty(AppState, "currentState", before);
    }
  });
  it("shows what was saved, with no error, when the source can't be reached", async () => {
    const s = setup(aView(), []);
    (s.sync.getState() as { connection: string }).connection = "offline";
    s.sync.refreshThread.mockRejectedValue(new ApiError("offline", "Can't reach the Cadenza server. Check your connection.", 0));
    await show(<ArtifactScreen id="t1" sourceName="Home" bar={bar} />, { ...s, viewerJs: "var CadenzaViewer={kept:1};" });
    expect(screen.getByTestId("artifact-saved")).toHaveTextContent("Can't reach Home. Showing what was saved.");
    expect(screen.getByRole("header", { name: "Login redesign" })).toBeTruthy();
    const page = screen.getByTestId("webview").props.source as { html: string };
    expect(page.html).toContain("CadenzaViewer={kept:1}");
    await act(() => screen.getByTestId("artifact-scroll").props.refreshControl.props.onRefresh());
    expect(screen.queryByText(/Check your connection/)).toBeNull();
  });
  it("names the files of the version that weren't saved for reading offline, with the source in reach or not", async () => {
    const s = setup(aView(), []);
    const files = { notKept: jest.fn(async () => ["demo.mp4", "big.zip"]) };
    await show(<ArtifactScreen id="t1" sourceName="Home" bar={bar} />, { ...s, files });
    expect(screen.getByTestId("artifact-not-saved")).toHaveTextContent("Not saved for reading offline: demo.mp4, big.zip.");
    await screen.unmount();
    (s.sync.getState() as { connection: string }).connection = "offline";
    await show(<ArtifactScreen id="t1" sourceName="Home" bar={bar} />, { ...s, files });
    expect(screen.getByTestId("artifact-saved")).toHaveTextContent(
      "Can't reach Home. Showing what was saved. Not saved for reading offline: demo.mp4, big.zip.",
    );
    expect(screen.queryByTestId("artifact-not-saved")).toBeNull();
  });
  it("says nothing about saving when every file of the version was saved", async () => {
    await show(<ArtifactScreen id="t1" sourceName="Home" bar={bar} />, setup(aView(), []));
    expect(screen.queryByTestId("artifact-not-saved")).toBeNull();
  });
  it("still says so when a refresh fails for another reason", async () => {
    const s = setup(aView(), []);
    s.sync.refreshThread.mockRejectedValue(new ApiError("internal", "Something went wrong", 500));
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.queryByTestId("artifact-saved")).toBeNull();
    await act(() => screen.getByTestId("artifact-scroll").props.refreshControl.props.onRefresh());
    expect(screen.getByText("Something went wrong.")).toBeTruthy();
  });
  it("keeps the files of the version shown, to read them later with no connection", async () => {
    const sha = "a".repeat(64);
    const view = aView();
    view.posts[0]!.attachments = [{ index: 0, file: { sha256: sha, size: 10, type: "image/png", name: "shot.png" } }];
    const files = { keep: jest.fn<Files["keep"]>(async () => undefined) };
    await show(<ArtifactScreen id="t1" bar={bar} />, { ...setup(view, []), files });
    expect(files.keep).toHaveBeenCalledWith({ [sha]: { type: "image/png", size: 10, name: "shot.png" } });
  });
  it("keeps the template and repo when an answer takes its row out of a filtered library", async () => {
    const row = { id: "t1", template: "before-after", repo: "acme/shop", session_id: "s_ab12cd" };
    let state = { libs: [{ items: [row] }] };
    let changed = () => {};
    const shell = fakeShell();
    Object.assign(shell.sources.library, {
      getState: () => state,
      subscribe: (f: () => void) => {
        changed = f;
        return () => undefined;
      },
    });
    await show(<ArtifactScreen id="t1" bar={bar} />, { ...setup(aView(), []), shell });
    const line = screen.getByTestId("artifact-meta").props.children as string;
    expect(line).toMatch(/^Before after · /);
    await act(async () => {
      state = { libs: [{ items: [] }] };
      changed();
    });
    expect(screen.getByTestId("artifact-meta").props.children).toBe(line);
    expect(screen.getByLabelText(/^Where this is: .*shop ab12$/)).toBeTruthy();
  });
  it("puts it in Recently viewed with its source", async () => {
    const recent = new RecentStore({ shelf: { read: async () => null, write: async () => undefined } });
    await recent.load();
    const s = { ...setup(aView(), []), shell: fakeShell({ recent }) };
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(recent.getState().entries).toEqual([
      expect.objectContaining({
        url: "https://cadenza.test/a/t1",
        kind: "artifact",
        title: aView().thread.title,
        where: "cadenza.test",
        source: "src1",
        id: "t1",
      }),
    ]);
  });
  it("⋯ has Reply and no dead comment-on-a-block control, and Reply opens the panel", async () => {
    const s = setup(aView(), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.queryByRole("header", { name: "Reply" })).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "More" }));
    expect(screen.queryByRole("menuitem", { name: "Comment on a block" })).toBeNull();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Reply" }));
    expect(screen.getByRole("header", { name: "Reply" })).toBeTruthy();
  });

  it("opens Reply at a comment whose pin is tapped, and at none from the menu", async () => {
    const pinned = (id: string, text: string) => aReply({ id, kind: "comment", text, spot: { attachment: 0 } });
    await show(<ArtifactScreen id="t1" bar={bar} />, setup(aView({ replies: [pinned("r1", "Too long"), pinned("r2", "Good")] }), []));
    const border = (id: string) =>
      StyleSheet.flatten(within(screen.getByTestId(`reply-${id}`)).getByTestId("sent-reply").props.style).borderColor;
    await fireEvent(screen.getByTestId("webview"), "message", {
      nativeEvent: { data: JSON.stringify({ type: "marker", id: "r2", k: "test-key" }) },
    });
    expect(screen.getByRole("header", { name: "Reply" })).toBeTruthy();
    expect(border("r2")).not.toBe(border("r1"));
    await fireEvent.press(screen.getByRole("button", { name: "Close" }));
    await fireEvent.press(screen.getByRole("button", { name: "More" }));
    await fireEvent.press(screen.getByRole("menuitem", { name: "Reply" }));
    expect(border("r2")).toBe(border("r1"));
  });

  it.each([
    ["shows a comment on your own version, with nowhere to write one nobody reads", "owner", false],
    ["takes a note on a version an agent made of your work", "agent", true],
  ])("a tapped pin %s", async (_, kind, writes) => {
    const view = aView({ thread: aThread({ kind: "upload" }), replies: [aReply({ id: "r1", kind: "comment", spot: { attachment: 0 } })] });
    view.posts = view.posts.map((p) => ({ ...p, made_by: { kind } }) as typeof p);
    await show(<ArtifactScreen id="t1" bar={bar} />, setup(view, []));
    await fireEvent(screen.getByTestId("webview"), "message", {
      nativeEvent: { data: JSON.stringify({ type: "marker", id: "r1", k: "test-key" }) },
    });
    expect(screen.getByTestId("reply-r1")).toBeTruthy();
    expect(!!screen.queryByLabelText("Your note")).toBe(writes);
  });

  it("keeps the version of an open picture when a newer one arrives, and shares the picture under its name", async () => {
    const sha256 = "a".repeat(64);
    const file = { sha256, size: 10, name: "old.png", type: "image/png" };
    const post = (id: string, seq: number, attachments: { index: number; file: typeof file }[]) => ({
      id,
      seq,
      title: id,
      attachments,
      created_at: 1,
    });
    const first = post("p1", 1, [{ index: 0, file }]);
    const s = setup(aView({ posts: [first] }), []);
    const ui = () => inApp(<ArtifactScreen id="t1" bar={bar} />, s);
    const { rerender } = await show(<ArtifactScreen id="t1" bar={bar} />, s);
    await pageSays(true);
    (s.sync.getState() as { threads: object }).threads = { t1: aView({ posts: [first, post("p2", 2, [])] }) };
    await rerender(ui());
    await fireEvent(screen.getByTestId("webview"), "message", {
      nativeEvent: { data: JSON.stringify({ type: "sendFile", id: 1, sha256, k: "test-key" }) },
    });
    await act(async () => undefined);
    expect(shareFile).toHaveBeenCalledWith("file:///old.png", "old.png", "image/png");
    expect(screen.getByRole("tab", { name: "Version 1 · p1", ...hidden }).props.accessibilityState).toEqual({ selected: true });
    await pageSays(false);
    expect(screen.getByRole("tab", { name: "Version 2 · p2" }).props.accessibilityState).toEqual({ selected: true });
  });

  it("passes the artifact language to the reader", async () => {
    mockInject.mockClear();
    const view = aView();
    view.posts[0]!.lang = "vi";
    await show(<ArtifactScreen id="t1" bar={bar} />, setup(view, []));
    await fireEvent(screen.getByTestId("webview"), "message", { nativeEvent: { data: JSON.stringify({ type: "ready", k: "test-key" }) } });
    expect(mockInject.mock.calls.some(([js]) => js.includes("__cz.render") && js.includes('"lang":"vi"'))).toBe(true);
  });

  it.each([
    ["an agent's work", {}, true],
    ["a copy opened from a file", { origin: { sender: "Mai", fingerprint: "3f2a", title: "Notes", version: 1, opened_at: 1 } }, false],
  ])("offers a comment on an opened picture where somebody reads it: %s", async (_, more, offered) => {
    mockInject.mockClear();
    await show(<ArtifactScreen id="t1" bar={bar} />, setup(aView(more), []));
    await fireEvent(screen.getByTestId("webview"), "message", { nativeEvent: { data: JSON.stringify({ type: "ready", k: "test-key" }) } });
    const drew = mockInject.mock.calls.map(([js]) => js).filter((js) => js.includes("__cz.render"));
    expect(drew.map((js) => js.includes("},true)"))).toEqual([offered]);
  });

  describe("a version with pages", () => {
    const slots = [{ name: "checks", label: "Plan / How we check", heading: "How we check" }];
    const pages = [
      { id: "start", title: "Review", slots: [] },
      { id: "plan", title: "Plan", slots: ["checks"] },
    ];
    const post = (id: string, seq: number) => ({ id, seq, title: id, attachments: [{ index: 0, data: { slots, pages } }], created_at: 1 });
    const says = (m: object) =>
      fireEvent(screen.getByTestId("webview"), "message", { nativeEvent: { data: JSON.stringify({ ...m, k: "test-key" }) } });
    const versionShown = (n: number) =>
      expect(screen.getByRole("tab", { name: new RegExp(`^Version ${n}`) }).props.accessibilityState).toEqual({ selected: true });

    it("opens the version a link names, also when that version only arrives later", async () => {
      const at = { post: "p1", place: { page: "plan" } };
      const s = setup(aView({ posts: [post("p1", 1), post("p2", 2)] }), []);
      const { rerender } = await show(<ArtifactScreen id="t1" bar={bar} at={at} />, s);
      versionShown(1);
      await rerender(inApp(<ArtifactScreen id="t1" bar={bar} at={{ post: "p3", place: { page: "plan" } }} />, s));
      versionShown(1);
      (s.sync.getState() as { threads: object }).threads = { t1: aView({ posts: [post("p1", 1), post("p2", 2), post("p3", 3)] }) };
      await rerender(inApp(<ArtifactScreen id="t1" bar={bar} at={{ post: "p3", place: { page: "plan" } }} />, s));
      versionShown(3);
    });

    it("keeps the bar over the pages above what scrolls", async () => {
      await show(<ArtifactScreen id="t1" bar={bar} />, setup(aView({ posts: [post("p1", 1)] }), []));
      await says({ type: "page", postId: "p1", page: "plan", depth: 0 });
      expect(within(screen.getByTestId("artifact-bar")).getByLabelText("Page 2 of 2")).toBeTruthy();
    });
  });
});

function mentioned(role = "owner", older = false, features = ["share"], own = false) {
  const person = { id: "p2", handle: "mai", name: "Mai Tran", server: "cz.test" };
  const item = {
    person: { ...person, id: "p3", handle: "lan", name: "Lan" },
    by_kind: own ? "owner" : "agent",
    remember: !own,
    level: own ? undefined : "edit",
    by_id: "s1",
    place: "p1",
    excerpt: "Ask @lan to check.",
  };
  let decided = false;
  const client = fakeClient({
    version: () => ({ features }),
    sharing: () => ({
      role,
      owner: { ...person, id: "p1", handle: "long" },
      people: [{ person, role: "view", state: "in" }],
      links: [],
      copies: [],
    }),
    "settings-mentions": () => {
      if (older) throw new ApiError("not_found", "Not found", 404);
      return { level: "edit" };
    },
    "mention-questions": () => {
      if (older) throw new ApiError("not_found", "Not found", 404);
      return { items: decided ? [] : [item] };
    },
    "mention-decide": () => {
      decided = true;
    },
    "share-person-set": () => ({}),
  });
  return { ...setup(aView({ replies: [aReply({ text: "Thanks @mai" })] }), []), client };
}
it.each([true, false])("answers one mention by account: allow %s", async (allow) => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  expect(screen.getByText(/later mentions of this person, then with Can edit/)).toBeTruthy();
  await fireEvent.press(screen.getByText(allow ? "Allow" : "Don't allow"));
  expect(s.client.call).toHaveBeenCalledWith("mention-decide", {
    params: { id: "t1", person: "p3" },
    body: allow ? { allow, remember: true } : { allow },
  });
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
});
it("says when the questions could not be read, and reads them again", async () => {
  const s = mentioned();
  const call = s.client.call.getMockImplementation()!;
  let offline = true;
  s.client.call.mockImplementation(async (name, opts) => {
    if (offline && name === "mention-questions") throw new ApiError("offline", "Offline", 0);
    return call(name, opts);
  });
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText("Couldn't load mentions.")).toBeTruthy();
  offline = false;
  await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  expect(screen.queryByText("Couldn't load mentions.")).toBeNull();
  offline = true;
  await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear()));
  expect(screen.getByText(/Ask @lan to check/)).toBeTruthy();
});
it("dismisses a mention allowed on another artifact", async () => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await screen.findByText(/Ask @lan to check/);
  await s.client.call("mention-decide", { params: { id: "t2", person: "p3" }, body: { allow: true } });
  await act(async () =>
    s.sync.onChange.mock.calls.forEach(([hear]) =>
      hear({ seq: 1, kind: "sharing.changed", thread: "t2", ref: "mention-shared:p3", at: 1 }),
    ),
  );
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
});
it("opens the person of a mention and confirms removal", async () => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "mention", handle: "mai", k: "test-key" }) },
  });
  expect(await screen.findByText("Mai Tran")).toBeTruthy();
  expect(screen.getByText("Can view")).toBeTruthy();
  await fireEvent.press(screen.getByTestId("person-remove"));
  await fireEvent.press(screen.getByTestId("person-yes"));
  expect(s.client.call).toHaveBeenCalledWith("share-person-set", { params: { id: "t1", person: "p2" }, body: { removed: true } });
});

it("lights a mention in a sent reply but never offers a member removal or decisions", async () => {
  const s = mentioned("edit");
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "marker", id: "r1", k: "test-key" }) },
  });
  await fireEvent.press(await screen.findByText("@mai"));
  expect(await screen.findByText("Mai Tran")).toBeTruthy();
  expect(screen.queryByTestId("person-remove")).toBeNull();
  expect(s.client.call.mock.calls.some(([name]) => name === "mention-questions")).toBe(false);
});
it("does not light a mention with just sharing on an old server", async () => {
  const s = mentioned("owner", true);
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "mention", handle: "mai", k: "test-key" }) },
  });
  expect(screen.queryByText("Mai Tran")).toBeNull();
});

it("uses the existing sharing read for mentions", async () => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  expect(s.client.call.mock.calls.filter(([name]) => name === "sharing")).toHaveLength(1);
});

it("checks for mention requests even if the server does not advertise sharing", async () => {
  const s = mentioned("owner", false, ["member-agents", "give"]);
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  expect(s.client.call.mock.calls.filter(([name]) => name === "sharing")).toHaveLength(1);
  expect(screen.getByTestId("artifact-who")).toHaveTextContent("Shared with 1");
});
it("lights a mention at the start of an answer inside its quotation marks", async () => {
  const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
  const reply = aReply({ kind: "answer", question: "q1", text: "@mai knows", delivered: true });
  const s = { ...setup(aView({ questions: [q], replies: [reply] }), []), client: mentioned().client };
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await within(screen.getByTestId("answered-row")).findByText("@mai")).toBeTruthy();
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "marker", id: "r1", k: "test-key" }) },
  });
  expect(within(screen.getByTestId("sent-reply")).getByText("@mai")).toBeTruthy();
});

it("retries the fallback probe when sync reconnects", async () => {
  const s = mentioned("owner", false, ["member-agents", "give"]);
  const call = s.client.call.getMockImplementation()!;
  let offline = true;
  s.client.call.mockImplementation(async (name, opts) => {
    if (offline && name === "settings-mentions") throw new ApiError("offline", "Offline", 0);
    return call(name, opts);
  });
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(s.client.call).toHaveBeenCalledWith("settings-mentions");
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
  offline = false;
  await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear()));
  expect(screen.queryByText(/Ask @lan to check/)).toBeTruthy();
  expect(s.client.call.mock.calls.filter(([name]) => name === "sharing")).toHaveLength(1);
});

it("a pending question read cannot undo a successful decision", async () => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  let release!: () => void;
  const barrier = new Promise<void>((resolve) => {
    release = resolve;
  });
  const call = s.client.call.getMockImplementation()!;
  let waiting = false;
  s.client.call.mockImplementation(async (name, opts) => {
    const result = await call(name, opts);
    if (name === "mention-questions" && !waiting) {
      waiting = true;
      await barrier;
    }
    return result;
  });
  await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear()));
  expect(waiting).toBe(true);
  await fireEvent.press(screen.getByText("Don't allow"));
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
  await act(async () => release());
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
});

it.each([
  "Chị xem:\n\n~~~\n@mai\n~~~",
  "~~~~\n~~~\n@mai\n~~~~",
  "Intro\n\n    @mai",
  "[@mai][m]\n\n[m]: https://example.org",
  "[@mai]\n\n[@mai]: /home",
])("leaves code or a link plain: %s", async (text) => {
  const s = { ...setup(aView({ replies: [aReply({ text })] }), []), client: mentioned().client };
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "marker", id: "r1", k: "test-key" }) },
  });
  expect(within(screen.getByTestId("sent-reply")).queryByText("@mai")).toBeNull();
});

it("does not probe an unsupported mention endpoint again on resync", async () => {
  const s = mentioned("owner", true, ["give"]);
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear()));
  expect(s.client.call.mock.calls.filter(([name]) => name === "settings-mentions")).toHaveLength(1);
  expect(s.client.call.mock.calls.some(([name]) => name === "sharing")).toBe(false);
});

it("keeps code in the answer plain and lights prose in its separate note", async () => {
  const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
  const reply = aReply({ kind: "answer", question: "q1", text: "~~~\n@mai", note: "Ask @mai", delivered: true });
  const s = { ...setup(aView({ questions: [q], replies: [reply] }), []), client: mentioned().client };
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(within(screen.getByTestId("answered-row")).getAllByText("@mai")).toHaveLength(1);
});

it("explains an owner mention and offers Invite on the artifact", async () => {
  const s = mentioned("owner", false, ["share"], true);
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await screen.findByText(/Ask @lan to check/);
  expect(screen.queryByText("Your mention didn’t invite @lan")).toBeTruthy();
  expect(screen.getByText(/You wrote: /)).toBeTruthy();
  await fireEvent.press(screen.getByText("Invite"));
  expect(s.client.call).toHaveBeenCalledWith("mention-decide", { params: { id: "t1", person: "p3" }, body: { allow: true } });
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
});
