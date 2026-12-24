import { describe, expect, it, jest } from "@jest/globals";
import type { ReactElement } from "react";
import { AppState, BackHandler } from "react-native";
import { act, fireEvent, screen } from "@testing-library/react-native";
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
import { ArtifactScreen } from "./ArtifactScreen";
import { screenReaderProblems } from "../../test/a11y";
import { libItem } from "../../test/library";

const mockInject = jest.fn();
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
  it("keeps your answer on the version, with what was asked, when, pickup and Take back", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const reply = aReply({ id: "r1", question: "q1", choice: "Blue", text: "", delivered: false });
    const s = setup(aView({ questions: [q], replies: [reply] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByTestId("answered-card")).toBeTruthy();
    expect(screen.getByText("Which colour?")).toBeTruthy();
    expect(screen.getByText("You answered Blue")).toBeTruthy();
    expect(screen.getByText("just now · Not picked up yet")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Take back your answer" }));
    expect(s.client.call).toHaveBeenCalledWith("reply-take-back", { params: { id: "r1" } });
    expect(s.shell.toast).toHaveBeenCalledWith("Taken back. Nothing was sent");
  });
  it("says the agent has your answer and offers no Take back once it does", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const reply = aReply({ id: "r1", question: "q1", verdict: "approve", text: "", delivered: true });
    const s = setup(aView({ questions: [q], replies: [reply] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByText("You approved")).toBeTruthy();
    expect(screen.getByText("just now · Claude Code has it")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Take back your answer" })).toBeNull();
  });
  it("answers again once the agent has your answer, as a correction", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const reply = aReply({ id: "r1", kind: "answer", question: "q1", choice: "Blue", text: "", delivered: true });
    const s = setup(aView({ questions: [q], replies: [reply] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    expect(screen.getByText("Claude Code already has your answer. A new one goes as a correction.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await fireEvent.press(screen.getByTestId("send-answer"));
    expect(s.client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { choice: "Red", text: undefined, again: true } });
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
    await fireEvent.press(screen.getByRole("button", { name: "Take back your answer" }));
    expect(s.shell.toast).toHaveBeenCalledWith("Taken back. Claude Code keeps your earlier answer");
  });
  it("says a correction can't reach a session that has ended, before you type one", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const reply = aReply({ id: "r1", kind: "answer", question: "q1", choice: "Blue", text: "", delivered: true, session_ended: true });
    const s = setup(aView({ questions: [q], replies: [reply] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    await fireEvent.press(screen.getByRole("button", { name: "Answer again" }));
    expect(
      screen.getByText(
        /session has ended, so it can't get a new answer\. Add a comment instead: if a session continues this work, it gets it\./,
      ),
    ).toBeTruthy();
    expect(screen.queryByTestId("send-answer")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByText(/session has ended/)).toBeNull();
  });
  it("says when the session of a waiting correction has ended, and still takes it back", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const first = aReply({ id: "r1", kind: "answer", question: "q1", choice: "Blue", text: "", delivered: true, session_ended: true });
    const fix = { ...first, id: "r2", choice: "Red", delivered: false, correction: true };
    const s = setup(aView({ questions: [q], replies: [first, fix] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByText("just now · Correction · Not picked up: the agent's session has ended")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Take back your answer" }));
    expect(s.client.call).toHaveBeenCalledWith("reply-take-back", { params: { id: "r2" } });
  });
  it("reads an open artifact again when a session is revoked or its CLI removed elsewhere", async () => {
    const s = setup(aView(), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    const changed = (kind: string) => act(async () => s.sync.onChange.mock.calls.forEach(([f]) => f({ seq: 2, at: 1, kind, ref: "m1" })));
    await changed("thread.created");
    expect(s.sync.scheduleThread).not.toHaveBeenCalled();
    await changed("machine.changed");
    expect(s.sync.scheduleThread).toHaveBeenCalledWith("t1");
  });
  describe("draws", () => {
    const copy = (v: ThreadView) => JSON.parse(JSON.stringify(v)) as ThreadView;
    const draws = () => mockInject.mock.calls.filter(([js]) => String(js).includes("__cz.render("));
    /** The artifact drawn once; reads puts another answer of the server on screen. */
    async function drawn(connection = "live") {
      mockInject.mockReset();
      const s = setup(aView(), []);
      let state = { ...s.sync.getState(), connection } as ReturnType<typeof s.sync.getState>;
      const listeners = new Set<() => void>();
      Object.assign(s.sync, { getState: () => state, subscribe: (f: () => void) => (listeners.add(f), () => void listeners.delete(f)) });
      await show(<ArtifactScreen id="t1" bar={bar} />, s);
      await fireEvent(screen.getByTestId("webview"), "message", {
        nativeEvent: { data: JSON.stringify({ type: "ready", k: "test-key" }) },
      });
      expect(draws()).toHaveLength(1);
      const reads = (view: ThreadView, now = connection) =>
        act(async () => {
          state = { ...state, threads: { t1: view }, connection: now } as typeof state;
          for (const f of listeners) f();
        });
      return { reads };
    }
    it("once for the same content read again, and again for a new version", async () => {
      const { reads } = await drawn();
      await reads(copy(aView()));
      await reads(copy(aView()));
      expect(draws()).toHaveLength(1);
      const next = copy(aView());
      next.posts.push({ ...next.posts[0]!, id: "p2", seq: 2, title: "Second draft" });
      await reads(next);
      expect(draws()).toHaveLength(2);
      expect(String(draws()[1]![0])).toContain("Second draft");
    });
    it("again when you pull to refresh, so files that failed are asked for again", async () => {
      await drawn();
      await act(() => screen.getByTestId("artifact-scroll").props.refreshControl.props.onRefresh());
      expect(draws()).toHaveLength(2);
    });
    it("again once the source is back when it was drawn without it, not after a short break", async () => {
      const without = await drawn("offline");
      await without.reads(copy(aView()), "live");
      expect(draws()).toHaveLength(2);
      await without.reads(copy(aView()), "offline");
      await without.reads(copy(aView()), "live");
      expect(draws()).toHaveLength(2);
    });
  });
  it("shows where it is, its title as a header and its status", async () => {
    const s = setup(aView(), []);
    await show(<ArtifactScreen id="t1" sourceName="Home" bar={bar} />, s);
    expect(screen.getByRole("header", { name: "Login redesign" })).toBeTruthy();
    expect(screen.getByLabelText("Where this is: Home, laptop, Claude Code")).toBeTruthy();
    expect(screen.getByTestId("artifact-meta").props.children).toMatch(/ago$|just now$/);
    expect(screen.getByTestId("post-view")).toBeTruthy();
  });
  it("shows round tabs for several rounds, the newest chosen, and switches rounds (UP-2)", async () => {
    const v = aView();
    const two = { ...v, posts: [v.posts[0]!, { ...v.posts[0]!, id: "p2", title: "Second draft" }] };
    const s = setup(two, []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByRole("tab", { name: "Version 2 · Second draft" }).props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByTestId("artifact-meta").props.children).toMatch(/^version 2 of 2/);
    await fireEvent.press(screen.getByRole("tab", { name: "Version 1 · First draft" }));
    expect(screen.getByRole("tab", { name: "Version 1 · First draft" }).props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByTestId("artifact-meta").props.children).toMatch(/^version 1 of 2/);
  });
  it("shows the done summary on a finished thread", async () => {
    const s = setup(aView({ thread: aThread({ status: "ready", summary: "Shipped the redesign" }) }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByText(/Finished: Shipped the redesign/)).toBeTruthy();
  });
  it("says an unpublished artifact is unpublished, and nothing on a published one", async () => {
    const taken = setup(aView({ thread: aThread({ kind: "canvas", unpublished: true }) }), []);
    const first = await show(<ArtifactScreen id="t1" bar={bar} />, taken);
    expect(screen.getByText("Unpublished. Agents you allowed see nothing until you publish again.")).toBeTruthy();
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
  it("shows a card for each open question only", async () => {
    const s = setup(aView({ questions: [aQuestion(), aQuestion({ id: "q2", status: "answered", text_html: "Old?" })] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getAllByTestId("ask-card")).toHaveLength(1);
    expect(screen.getByText("Which colour?")).toBeTruthy();
  });
  it("sends an answer on the first tap of Send while the note's keyboard is up", async () => {
    const s = setup(aView({ questions: [aQuestion()] }), []);
    await show(<ArtifactScreen id="t1" bar={bar} />, s);
    expect(screen.getByTestId("artifact-scroll").props.keyboardShouldPersistTaps).toBe("handled");
    // The note opens after a choice.
    await fireEvent.press(screen.getAllByRole("radio")[0]!);
    const note = screen.getByLabelText("Note, optional");
    await fireEvent(note, "focus");
    await fireEvent.changeText(note, "Ship it");
    await fireEvent.press(screen.getByTestId("send-answer"));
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
    expect(line).toMatch(/^Before after · 1 version/);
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
});
