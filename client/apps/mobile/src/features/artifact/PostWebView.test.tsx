import { renderTrace } from "../../test/renderTrace";
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import * as ReactNative from "react-native";
import { Dimensions, Linking, Platform } from "react-native";
import { act, fireEvent, render as renderBare, screen } from "@testing-library/react-native";
import { EMPTY_PAGE } from "../../lib/hostFrames";
import { ApiError } from "@cadenza/app-transport";
import { jsCall, type HostMarker, type HostPost } from "../../lib/bridge";
import type { HostQuestion } from "../../lib/hostQuestions";
import { PostWebView } from "./PostWebView";
import { AppearanceContext } from "../../theme";
import { screenReaderProblems } from "../../test/a11y";
import { SafeArea } from "../../test/safeArea";

const render = (ui: Parameters<typeof renderBare>[0]) => renderBare(ui, { wrapper: SafeArea });

const mockInject = jest.fn();
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));
jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  function WebView(props: { ref?: unknown }) {
    React.useImperativeHandle(props.ref as never, () => ({ injectJavaScript: mockInject }));
    return React.createElement(View, { ...props, ref: undefined, testID: "webview" });
  }
  return { WebView };
});

const SHA = "a".repeat(64);
const PDF = { index: 0, file: { sha256: SHA, size: 1, name: "a.pdf", type: "application/pdf" } };
const POSTS: HostPost[] = [{ id: "p1", title: "First draft", summary_html: "<p>The &amp; cut</p>", attachments: [PDF] }];
const MARKERS: Record<string, HostMarker[]> = { p1: [{ id: "r1", spot: { attachment: 0 }, label: "1" }] };

function setup() {
  const props = {
    serverUrl: "https://cadenza.test",
    posts: POSTS,
    markers: MARKERS,
    resolveFile: jest.fn<(sha256: string, again?: boolean) => Promise<string>>(async () => "https://files.test/a"),
    onSpot: jest.fn(),
    onMarker: jest.fn(),
    full: false,
    onFull: jest.fn(),
  };
  return props;
}

const webPage = () => (screen.getByTestId("webview").props.source as { html: string }).html;
/** Lets the WebView mount: it waits two frames. */
const frames = () => act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
const post = (msg: unknown) => fireEvent(screen.getByTestId("webview"), "message", { nativeEvent: { data: JSON.stringify(msg) } });
/** A message from the host page, which signs each one with the bridge key. */
const send = (msg: object) => post({ ...msg, k: "test-key" });

beforeEach(() => {
  mockInject.mockReset();
});

describe("PostWebView", () => {
  it("has a page without its viewer ask again, and draws the posts anew in the same page once it is there", async () => {
    await render(<PostWebView {...setup()} />);
    await frames();
    await send({ type: "ready" });
    const page = webPage();
    jest.useFakeTimers();
    try {
      await send({ type: "error", message: "viewer not loaded" });
      mockInject.mockReset();
      await act(async () => void jest.advanceTimersByTime(5_000));
      expect(mockInject.mock.calls).toEqual([[jsCall("again")]]);
      await send({ type: "ready" });
      expect(mockInject).toHaveBeenCalledWith(jsCall("render", POSTS));
      expect(mockInject).toHaveBeenCalledWith(jsCall("markers", "p1", MARKERS.p1));
      expect(webPage()).toBe(page);
      mockInject.mockReset();
      await act(async () => void jest.advanceTimersByTime(60_000));
      expect(mockInject).not.toHaveBeenCalled();
    } finally {
      jest.useRealTimers();
    }
  });
  it("asks for a new link when the page says that the last one didn't help, and says when the server refused", async () => {
    const props = setup();
    await render(<PostWebView {...props} />);
    await frames();
    await send({ type: "resolve", id: 1, sha256: SHA });
    expect(props.resolveFile).toHaveBeenLastCalledWith(SHA);
    await send({ type: "resolve", id: 2, sha256: SHA, again: true });
    expect(props.resolveFile).toHaveBeenLastCalledWith(SHA, true);
    props.resolveFile.mockRejectedValueOnce(new ApiError("not_found", "gone", 404));
    await send({ type: "resolve", id: 3, sha256: SHA });
    expect(mockInject).toHaveBeenLastCalledWith(jsCall("resolved", 3, null, 404));
    props.resolveFile.mockRejectedValueOnce(new ApiError("offline", "no answer", 0));
    await send({ type: "resolve", id: 4, sha256: SHA });
    expect(mockInject).toHaveBeenLastCalledWith(jsCall("resolved", 4, null));
  });
  it("tells the page when the source is away and when it answers again, and a new page that it still is away", async () => {
    const told = () => mockInject.mock.calls.flat().filter((js) => String(js).includes("__cz.server("));
    const props = setup();
    const view = await render(<PostWebView {...props} />);
    await frames();
    await send({ type: "ready" });
    expect(told()).toEqual([]);
    await view.rerender(<PostWebView {...props} away />);
    await send({ type: "ready" });
    expect(told()).toEqual([jsCall("server", true), jsCall("server", true)]);
    await view.rerender(<PostWebView {...props} />);
    expect(told().slice(2)).toEqual([jsCall("server", false)]);
  });
  it("draws a post anew with the next reply while a file is missing, and no longer once it came", async () => {
    const draws = () => mockInject.mock.calls.flat().filter((js) => String(js).includes("__cz.render(")).length;
    const props = setup();
    const view = await render(<PostWebView {...props} />);
    await frames();
    await send({ type: "ready" });
    props.resolveFile.mockRejectedValueOnce(new ApiError("offline", "no answer", 0));
    await send({ type: "resolve", id: 1, sha256: SHA });
    await view.rerender(<PostWebView {...props} posts={[...POSTS]} />);
    expect(draws()).toBe(2);
    props.resolveFile.mockRejectedValueOnce(new ApiError("offline", "no answer", 0));
    await send({ type: "resolve", id: 2, sha256: SHA });
    await send({ type: "resolve", id: 3, sha256: SHA, again: true });
    await view.rerender(<PostWebView {...props} posts={[...POSTS]} />);
    expect(draws()).toBe(2);
  });
  it("hands the page the viewer part it asks for, or nothing when there is none", async () => {
    const part = jest.fn(async (name: string) => (name === "chart" ? "window.CadenzaViewerLazy={chart:{}}" : undefined));
    await render(<PostWebView {...setup()} part={part} />);
    await frames();
    await send({ type: "part", name: "chart" });
    await send({ type: "part", name: "diagram" });
    expect(part).toHaveBeenCalledWith("chart");
    expect(mockInject).toHaveBeenCalledWith(jsCall("part", "chart", "window.CadenzaViewerLazy={chart:{}}"));
    expect(mockInject).toHaveBeenCalledWith(jsCall("part", "diagram", null));
  });
  it("hands the page the text of a kept file it asks to read, or nothing when it isn't kept", async () => {
    const readKept = jest.fn(async (sha256: string) => (sha256 === SHA ? "a,b\n1,2" : undefined));
    await render(<PostWebView {...setup()} readKept={readKept} />);
    await frames();
    await send({ type: "read", id: 4, sha256: SHA });
    await send({ type: "read", id: 5, sha256: "f".repeat(64) });
    expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", 4, "a,b\n1,2"));
    expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", 5, null));
  });
  it("opens a file the phone kept from the phone, not as a link", async () => {
    const openKept = jest.fn();
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await render(<PostWebView {...setup()} openKept={openKept} />);
    await frames();
    await send({ type: "open", url: `cadenza-kept:${SHA}` });
    expect(openKept).toHaveBeenCalledWith(SHA);
    expect(open).not.toHaveBeenCalled();
  });
  it("takes the page's height, so the screen's one scroll view shows the whole round (UP-1)", async () => {
    await render(<PostWebView {...setup()} />);
    await frames();
    await send({ type: "ready" });
    await send({ type: "height", px: 1234 });
    expect(screen.getByTestId("post-view")).toHaveStyle({ height: 1234 });
    expect(screenReaderProblems()).toEqual([]);
  });
  it("tells the page how tall the window is, again when the phone folds or turns", async () => {
    const before = Dimensions.get("window");
    const resize = (width: number, height: number) => act(() => Dimensions.set({ window: { ...before, width, height } }));
    await resize(933, 704);
    await render(<PostWebView {...setup()} />);
    await frames();
    const page = webPage();
    await send({ type: "ready" });
    expect(mockInject).toHaveBeenCalledWith(jsCall("screen", 704));
    await resize(411, 960);
    expect(mockInject).toHaveBeenCalledWith(jsCall("screen", 960));
    expect(webPage()).toBe(page);
    await resize(before.width, before.height);
  });
  it("is as large as the phone's text size asks: an iPhone leaves that to the page, Android does it itself", async () => {
    const size = jest.spyOn(ReactNative, "useWindowDimensions").mockReturnValue({ width: 360, height: 800, scale: 3, fontScale: 2 });
    const large = await render(<PostWebView {...setup()} />);
    await frames();
    expect(webPage()).toContain("font:34px/54px");
    expect(webPage()).toContain("--cz-u:2px;");
    expect(webPage()).toContain("h3{font:600 30px/48px");
    await large.unmount();
    const os = jest.replaceProperty(Platform, "OS", "android");
    await render(<PostWebView {...setup()} />);
    await frames();
    expect(webPage()).toContain("font:17px/27px");
    expect(webPage()).toContain("--cz-u:1px;");
    os.restore();
    size.mockRestore();
  });
  it("follows the phone's text size while it is open, without loading again", async () => {
    const before = Dimensions.get("window");
    const textSize = (fontScale: number) => act(() => Dimensions.set({ window: { ...before, fontScale } }));
    const os = jest.replaceProperty(Platform, "OS", "android");
    await textSize(2);
    await render(<PostWebView {...setup()} />);
    await frames();
    const page = webPage();
    // Android gives a new page the size itself. React Native can still have an older one: it looks only as the app comes back.
    expect(screen.getByTestId("webview").props.textZoom).toBeUndefined();
    await textSize(1);
    expect(screen.getByTestId("webview").props.textZoom).toBe(100);
    await textSize(2);
    expect(screen.getByTestId("webview").props.textZoom).toBe(200);
    expect(webPage()).toBe(page);
    await textSize(before.fontScale);
    os.restore();
  });
  it("fills its parent in full screen and takes its height back after, in the same WebView", async () => {
    const p = setup();
    const { rerender } = await render(<PostWebView {...p} />);
    await frames();
    await send({ type: "ready" });
    await send({ type: "height", px: 500 });
    const page = webPage();
    await post({ type: "fullscreen", on: true });
    expect(p.onFull).not.toHaveBeenCalledWith(true);
    await send({ type: "fullscreen", on: true });
    expect(p.onFull).toHaveBeenLastCalledWith(true);
    mockInject.mockReset();
    await rerender(<PostWebView {...p} full />);
    expect(screen.getByTestId("post-view")).toHaveStyle({ position: "absolute", top: 0, bottom: 0, left: 0, right: 0 });
    expect(screen.getByTestId("post-view")).not.toHaveStyle({ height: 500 });
    expect(mockInject).not.toHaveBeenCalled();
    await rerender(<PostWebView {...p} />);
    expect(screen.getByTestId("post-view")).toHaveStyle({ height: 500 });
    expect(webPage()).toBe(page);
    expect(mockInject.mock.calls).toEqual([[jsCall("leaveFullScreen")]]);
  });
  it("lets a web page take the drags on it while the screen can still be scrolled around it", async () => {
    const file = (type: string) => ({ index: 0, file: { sha256: SHA, size: 1, name: "a", type } });
    const block = { index: 0, template: "x", data: { slots: [{ block: "webpage" }] } };
    const nested = () => screen.getByTestId("webview").props.nestedScrollEnabled as boolean;
    const show = async (attachments: HostPost["attachments"], px: number, full = false) => {
      const view = await render(<PostWebView {...setup()} posts={[{ id: "p1", title: "", attachments }]} full={full} />);
      await frames();
      await send({ type: "height", px });
      const taken = nested();
      await view.unmount();
      return taken;
    };
    expect(await show([file("text/html")], 700)).toBe(true);
    expect(await show([block], 700)).toBe(true);
    expect(await show([file("text/html")], 1300)).toBe(false);
    expect(await show([file("text/plain")], 700)).toBe(false);
    expect(await show([file("text/html")], 1300, true)).toBe(true);
  });
  it("draws what arrived during full screen only once the reader leaves it", async () => {
    const p = setup();
    const { rerender } = await render(<PostWebView {...p} />);
    await frames();
    await send({ type: "ready" });
    await rerender(<PostWebView {...p} full />);
    const newer: HostPost[] = [{ id: "p2", title: "Second draft", attachments: [] }];
    await rerender(<PostWebView {...p} posts={newer} full />);
    expect(mockInject).not.toHaveBeenCalledWith(jsCall("render", newer));
    await rerender(<PostWebView {...p} posts={newer} />);
    expect(mockInject).toHaveBeenCalledWith(jsCall("render", newer));
  });
  it("shows a comment just written on an open picture, without drawing the post again", async () => {
    const p = { ...setup(), comments: { postId: "p1", write: true, counts: {} } };
    const { rerender } = await render(<PostWebView {...p} />);
    await frames();
    await send({ type: "ready" });
    expect(mockInject).toHaveBeenCalledWith(jsCall("render", POSTS, {}, true));
    await rerender(<PostWebView {...p} full commenting />);
    mockInject.mockReset();
    const more = { p1: [...MARKERS.p1!, { id: "r2", spot: { attachment: 0, x: 0.5, y: 0.5 }, label: "2" }] };
    await rerender(<PostWebView {...p} markers={more} full commenting />);
    expect(mockInject.mock.calls).toEqual([[jsCall("markers", "p1", more.p1)]]);
    await rerender(<PostWebView {...p} markers={more} full />);
    expect(mockInject).toHaveBeenLastCalledWith(jsCall("commented"));
    await rerender(<PostWebView {...p} markers={more} />);
    const drew = mockInject.mock.calls.filter(([js]) => ["render", "markers"].some((fn) => String(js).includes(`__cz.${fn}`)));
    expect(drew).toHaveLength(1);
  });
  it("saves an opened picture or hands it on, and tells the page how that went", async () => {
    const saveFile = jest.fn(async () => "left");
    const sendFile = jest.fn(() => Promise.reject(new Error("offline")));
    const { rerender } = await render(<PostWebView {...setup()} saveFile={saveFile} sendFile={sendFile} />);
    await frames();
    await send({ type: "saveFile", id: 3, sha256: SHA });
    await send({ type: "sendFile", id: 4, sha256: SHA });
    expect([saveFile.mock.calls, sendFile.mock.calls]).toEqual([[[SHA]], [[SHA]]]);
    expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", 3, "left"));
    expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", 4, null));
    await rerender(<PostWebView {...setup()} />);
    await send({ type: "saveFile", id: 5, sha256: SHA });
    expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", 5, null));
    // An agent's page can't sign a message, so it can't ask for a file.
    await post({ type: "saveFile", id: 6, sha256: SHA });
    expect(saveFile).toHaveBeenCalledTimes(1);
  });
  it("waits a frame, then hands the viewer the posts and markers, scrolling with the screen, not on its own", async () => {
    // The frames are held here: on a busy machine real ones pass while the screen is drawn.
    const held: FrameRequestCallback[] = [];
    const ask = jest.spyOn(globalThis, "requestAnimationFrame").mockImplementation((f) => held.push(f));
    await render(<PostWebView {...setup()} />);
    expect(screen.queryByTestId("webview")).toBeNull();
    await act(async () => held.shift()?.(0));
    expect(screen.queryByTestId("webview")).toBeNull();
    await act(async () => held.shift()?.(0));
    ask.mockRestore();
    const web = screen.getByTestId("webview");
    expect(web.props.source).toEqual(expect.objectContaining({ baseUrl: "https://cadenza.test" }));
    expect(web.props.domStorageEnabled).toBe(false);
    expect(web.props.allowFileAccess).toBe(false);
    expect(web.props.scrollEnabled).toBe(false);
    await send({ type: "ready" });
    expect(mockInject).toHaveBeenCalledWith(jsCall("render", POSTS));
    expect(mockInject).toHaveBeenCalledWith(jsCall("markers", "p1", MARKERS.p1));
  });
  it("runs the viewer the phone kept, and waits for it before showing the page", async () => {
    let give: (js: string | undefined) => void = () => undefined;
    const viewer = jest.fn(() => new Promise<string | undefined>((done) => (give = done)));
    await render(<PostWebView {...setup()} viewer={viewer} />);
    await frames();
    expect(screen.queryByTestId("webview")).toBeNull();
    await act(async () => give("var CadenzaViewer={kept:1};"));
    const html = (screen.getByTestId("webview").props.source as { html: string }).html;
    expect(html).toContain("CadenzaViewer={kept:1}");
    expect(html).not.toContain('src="/viewer/viewer.js"');
  });
  it("loads the viewer from the server when the phone kept none, or can't read it", async () => {
    const page = () => (screen.getByTestId("webview").props.source as { html: string }).html;
    const first = await render(<PostWebView {...setup()} viewer={async () => undefined} />);
    await frames();
    expect(page()).toContain('src="/viewer/viewer.js"></script>');
    await first.unmount();
    await render(<PostWebView {...setup()} viewer={() => Promise.reject(new Error("disk"))} />);
    await frames();
    expect(page()).toContain('src="/viewer/viewer.js"></script>');
  });
  it("resolves a file link for the viewer, or null when it fails", async () => {
    const p = setup();
    await render(<PostWebView {...p} />);
    await frames();
    await send({ type: "resolve", id: 3, sha256: SHA });
    expect(p.resolveFile).toHaveBeenCalledWith(SHA);
    expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", 3, "https://files.test/a"));
    p.resolveFile.mockRejectedValueOnce(new Error("gone"));
    await send({ type: "resolve", id: 4, sha256: SHA });
    expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", 4, null));
  });
  it("loads the page again to draw a picture kept outside the server, and asks for it anew", async () => {
    const image = { index: 0, file: { sha256: SHA, size: 1, name: "a.png", type: "image/png" } };
    const p = { ...setup(), serverUrl: "https://storage.test", posts: [{ id: "p1", title: "", attachments: [image] }] };
    const html = () => (screen.getByTestId("webview").props.source as { html: string }).html;
    const { rerender } = await render(<PostWebView {...p} />);
    await frames();
    await send({ type: "ready" });
    expect(html()).toContain("img-src 'self' data: blob:;");
    mockInject.mockReset();
    await send({ type: "resolve", id: 1, sha256: SHA });
    expect(html()).toContain("img-src 'self' data: blob: https://files.test;");
    expect(mockInject).not.toHaveBeenCalled();
    await send({ type: "ready" });
    expect(mockInject).toHaveBeenCalledWith(jsCall("render", p.posts));
    await send({ type: "resolve", id: 1, sha256: SHA });
    expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", 1, "https://files.test/a"));
    // The next page starts with it.
    await rerender(<PostWebView {...p} key="next" />);
    await frames();
    expect(html()).toContain("https://files.test;");
  });
  it("keeps a running pick when the page loads again for a picture from elsewhere", async () => {
    const image = { index: 0, file: { sha256: SHA, size: 1, name: "a.png", type: "image/png" } };
    const p = { ...setup(), serverUrl: "https://elsewhere.test", posts: [{ id: "p1", title: "", attachments: [image] }] };
    await render(<PostWebView {...p} pickFor="p1" />);
    await frames();
    await send({ type: "ready" });
    expect(mockInject).toHaveBeenCalledWith(jsCall("pick", "p1"));
    mockInject.mockReset();
    await send({ type: "resolve", id: 1, sha256: SHA });
    expect(mockInject).not.toHaveBeenCalled();
    await send({ type: "ready" });
    const sent = mockInject.mock.calls.map(([js]) => js);
    expect(sent.indexOf(jsCall("pick", "p1"))).toBeGreaterThan(sent.indexOf(jsCall("render", p.posts)));
  });
  it("passes spots and markers up, opens links outside and drops bad messages", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    const p = setup();
    await render(<PostWebView {...p} />);
    await frames();
    await send({ type: "spot", postId: "p1", spot: { attachment: 0, line: 3 } });
    expect(p.onSpot).toHaveBeenCalledWith("p1", { attachment: 0, line: 3 });
    await send({ type: "marker", id: "r1" });
    expect(p.onMarker).toHaveBeenCalledWith("r1");
    await send({ type: "open", url: "https://example.com" });
    expect(open).toHaveBeenCalledWith("https://example.com");
    await send({ type: "open", url: "javascript:alert(1)" });
    await post({ type: "open", url: "https://from-an-agent-frame.test" });
    await send({ type: "spot", postId: "p1", spot: { attachment: -1 } });
    expect(open).toHaveBeenCalledTimes(1);
    expect(p.onSpot).toHaveBeenCalledTimes(1);
    open.mockRestore();
  });
  it("loads only the host page and the frames of its web pages, and hands no other address to the phone", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await render(<PostWebView {...setup()} />);
    await frames();
    const web = screen.getByTestId("webview").props;
    // Every address comes to the app, which decides.
    expect(web.originWhitelist).toEqual(["*"]);
    const should = web.onShouldStartLoadWithRequest as (r: object) => boolean;
    const FRAME = EMPTY_PAGE;
    for (const [url, isTopFrame] of [
      ["about:blank", true],
      ["about:blank", false],
      ["https://cadenza.test/", true],
      [FRAME, false],
      [`${FRAME}#section`, false],
      // Android names no frame.
      [FRAME, undefined],
    ])
      expect([url, should({ url, isTopFrame })]).toEqual([url, true]);
    for (const [url, isTopFrame] of [
      [FRAME, true],
      ["about:srcdoc#section", true],
      ["blob:https://cadenza.test/1b4e28ba", undefined],
      [`${FRAME}x`, undefined],
      ["https://other.test/", true],
      ["https://other.test/", undefined],
      ["https://frame.test/", false],
      ["https://cadenza.test/a/1", true],
      ["cadenza://open", true],
      ["tel:123", undefined],
      ["data:text/html,x", undefined],
      ["file:///etc/passwd", true],
    ])
      expect([url, should({ url, isTopFrame })]).toEqual([url, false]);
    expect(open).not.toHaveBeenCalled();
    open.mockRestore();
  });
  it("shows no empty page in place of the one that is open, but lets a frame start empty", async () => {
    await render(<PostWebView {...setup()} />);
    await frames();
    const may = (isTopFrame?: boolean) =>
      (screen.getByTestId("webview").props.onShouldStartLoadWithRequest as (r: object) => boolean)({ url: "about:blank", isTopFrame });
    expect(may(true)).toBe(true);
    await send({ type: "ready" });
    expect([may(true), may(false), may()]).toEqual([false, true, true]);
  });
  it("stops a web page that floods the app, not one that says a lot, and opens the artifact again when asked", async () => {
    const now = jest.spyOn(Date, "now").mockReturnValue(1_000_000);
    const p = setup();
    const { rerender } = await render(<PostWebView {...p} full />);
    await frames();
    await send({ type: "ready" });
    const tell = (times: number, data: string) =>
      act(async () => {
        const { onMessage } = screen.getByTestId("webview").props as { onMessage: (e: object) => void };
        for (let i = 0; i < times; i++) onMessage({ nativeEvent: { data } });
      });
    await tell(3000, JSON.stringify({ type: "height", px: 700, k: "test-key" }));
    await tell(1000, "x");
    now.mockReturnValue(1_001_000);
    await tell(1000, "x");
    expect(screen.getByTestId("webview")).toBeOnTheScreen();
    p.onFull.mockClear();
    await tell(500, "x");
    expect(screen.queryByTestId("webview")).toBeNull();
    expect(p.onFull.mock.calls).toEqual([[false]]);
    await rerender(<PostWebView {...p} />);
    expect(screen.getByText("A web page in this artifact kept the app busy, so it was stopped.")).toBeOnTheScreen();
    expect(screenReaderProblems()).toEqual([]);
    mockInject.mockReset();
    await fireEvent.press(screen.getByRole("button", { name: "Open again" }));
    expect(screen.getByTestId("webview")).toBeOnTheScreen();
    await send({ type: "ready" });
    expect(mockInject).toHaveBeenCalledWith(jsCall("render", POSTS));
    now.mockRestore();
  });
  it("gives the page only files of the posts it shows", async () => {
    const other = "e".repeat(64);
    const p = {
      ...setup(),
      openKept: jest.fn(),
      readKept: jest.fn(async () => "x"),
      saveFile: jest.fn(async () => "saved"),
      sendFile: jest.fn(async () => "sent"),
    };
    await render(<PostWebView {...p} />);
    await frames();
    await send({ type: "ready" });
    for (const [id, type] of ["resolve", "read", "saveFile", "sendFile"].entries()) {
      await send({ type, id, sha256: other });
      expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", id, null));
    }
    await send({ type: "open", url: `cadenza-kept:${other}` });
    for (const f of [p.resolveFile, p.openKept, p.readKept, p.saveFile, p.sendFile]) expect(f).not.toHaveBeenCalled();
    await send({ type: "resolve", id: 9, sha256: SHA });
    expect(p.resolveFile).toHaveBeenCalledWith(SHA);
  });
  it("still gives the file of a post that stays drawn in full screen while a newer one waits", async () => {
    const p = setup();
    const { rerender } = await render(<PostWebView {...p} />);
    await frames();
    await send({ type: "ready" });
    await rerender(<PostWebView {...p} full posts={[{ id: "p2", title: "Next", attachments: [] }]} />);
    await send({ type: "resolve", id: 1, sha256: SHA });
    expect(p.resolveFile).toHaveBeenCalledWith(SHA);
  });
  it("opens one link at a time", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    const now = jest.spyOn(Date, "now").mockReturnValue(1_000_000);
    await render(<PostWebView {...setup()} />);
    await frames();
    for (const n of [1, 2, 3]) await send({ type: "open", url: `https://example.com/${n}` });
    now.mockReturnValue(1_001_000);
    await send({ type: "open", url: "mailto:a@example.com" });
    expect(open.mock.calls).toEqual([["https://example.com/1"], ["mailto:a@example.com"]]);
    now.mockRestore();
    open.mockRestore();
  });
  it("loads the page again to read a text file kept outside the server, but not for one the app opens", async () => {
    const text = { index: 0, file: { sha256: SHA, size: 1, name: "a.csv", type: "application/octet-stream" } };
    const p = { ...setup(), serverUrl: "https://texts.test" };
    const { rerender } = await render(<PostWebView {...p} serverUrl="https://pdfs.test" />);
    await frames();
    await send({ type: "resolve", id: 1, sha256: SHA });
    expect(mockInject).toHaveBeenCalledWith(jsCall("resolved", 1, "https://files.test/a"));
    await rerender(<PostWebView {...p} key="text" posts={[{ id: "p1", title: "", attachments: [text] }]} />);
    await frames();
    expect(webPage()).toContain("connect-src 'self' data:;");
    await send({ type: "resolve", id: 2, sha256: SHA });
    expect(webPage()).toContain("connect-src 'self' data: https://files.test;");
  });
  it("changes the look of the page in place when light and dark switch, without loading or drawing it again", async () => {
    const p = { ...setup(), pickFor: "p1" };
    const at = (look: "light" | "dark") => (
      <AppearanceContext.Provider value={look}>
        <PostWebView {...p} />
      </AppearanceContext.Provider>
    );
    const { rerender } = await render(at("light"));
    await frames();
    const page = webPage();
    await send({ type: "ready" });
    await send({ type: "height", px: 900 });
    mockInject.mockReset();
    await rerender(at("dark"));
    expect(webPage()).toBe(page);
    const calls = () => mockInject.mock.calls.map(([js]) => String(js));
    expect(calls()).toHaveLength(1);
    expect(calls()[0]).toMatch(/\.look\("dark",".*color-scheme:dark/);
    expect(screen.getByTestId("post-view")).toHaveStyle({ height: 900 });
    // One that loads again has its first look: it gets this one before the posts.
    mockInject.mockReset();
    await send({ type: "ready" });
    const looks = calls().findIndex((js) => js.includes('.look("dark",'));
    expect(looks).toBeGreaterThanOrEqual(0);
    expect(calls().indexOf(jsCall("render", POSTS))).toBeGreaterThan(looks);
    mockInject.mockReset();
    await rerender(at("light"));
    expect(calls()[0]).toMatch(/\.look\("light",".*color-scheme:light/);
  });

  describe("a post with pages", () => {
    const PAGED: HostPost[] = [
      {
        id: "p1",
        title: "Plan",
        attachments: [
          { index: 0, data: { slots: [], pages: [] } },
          { ...PDF, index: 1 },
        ],
      },
    ];
    const again = (): HostPost[] => JSON.parse(JSON.stringify(PAGED)) as HostPost[];
    const drawnWith = () => mockInject.mock.calls.map(([js]) => String(js)).filter((js) => js.includes(".render("));
    async function shown() {
      const p = { ...setup(), posts: PAGED, onDraw: jest.fn() };
      const view = await render(<PostWebView {...p} />);
      await frames();
      await send({ type: "ready" });
      await send({ type: "page", postId: "p1", page: "plan", part: "checks", depth: 1 });
      return { p, ...view };
    }

    it("lets the server's address in for a page of its own only, and replaces a page that went elsewhere", async () => {
      await shown();
      const web = () => screen.getByTestId("webview");
      const may = () =>
        (web().props.onShouldStartLoadWithRequest as (r: object) => boolean)({ url: `${setup().serverUrl}/`, isTopFrame: true });
      const goes = (url: string) => fireEvent(web(), "loadStart", { nativeEvent: { url } });
      expect(may()).toBe(false);
      const old = web();
      for (const url of ["about:blank", setup().serverUrl, `${setup().serverUrl}/`, "data:text/html,x"]) await goes(url);
      expect(web() === old).toBe(true);
      mockInject.mockReset();
      await goes("https://other.test/?words");
      expect(web() === old).toBe(false);
      expect(may()).toBe(true);
      expect(mockInject).not.toHaveBeenCalled();
      // The new one's own first load is none of that.
      const next = web();
      await goes("https://other.test/");
      expect(web() === next).toBe(true);
      await send({ type: "ready" });
      expect(may()).toBe(false);
      expect(drawnWith()).toHaveLength(1);
    });

    it.each(["renderProcessGone", "contentProcessDidTerminate"])("replaces the viewer after %s without losing the page", async (event) => {
      await shown();
      await send({ type: "height", px: 1234 });
      const old = screen.getByTestId("webview");
      await fireEvent(old, event, { nativeEvent: {} });
      expect(screen.getByTestId("webview") === old).toBe(false);
      expect(screen.getByTestId("post-view")).toHaveStyle({ height: 1234 });
      await send({ type: "ready" });
      expect(drawnWith()[1]).toBe(jsCall("render", PAGED, { p1: { page: "plan" } }));
    });

    it("only changes the pins when a comment comes in, so the reader stays where they are", async () => {
      const { p, rerender } = await shown();
      const two = { p1: [...MARKERS.p1!, { id: "r2", spot: { attachment: 0 }, label: "2" }] };
      await rerender(<PostWebView {...p} posts={again()} markers={two} />);
      expect(drawnWith()).toHaveLength(1);
      expect(mockInject).toHaveBeenLastCalledWith(jsCall("markers", "p1", two.p1));
      await rerender(<PostWebView {...p} posts={again()} markers={{}} />);
      expect(mockInject).toHaveBeenLastCalledWith(jsCall("markers", "p1", []));
      expect(p.onDraw).toHaveBeenCalledTimes(1);
    });

    it("draws again after a file failed, on the page the reader was on", async () => {
      const { p, rerender } = await shown();
      p.resolveFile.mockRejectedValueOnce(new Error("offline"));
      await send({ type: "resolve", id: 1, sha256: SHA });
      await rerender(<PostWebView {...p} posts={again()} />);
      expect(drawnWith()).toEqual([jsCall("render", PAGED), jsCall("render", PAGED, { p1: { page: "plan" } })]);
      expect(p.onDraw).toHaveBeenCalledTimes(2);
    });

    it("draws again on that page when the viewer's page itself loaded anew", async () => {
      await shown();
      await send({ type: "ready" });
      expect(drawnWith()).toHaveLength(2);
      expect(drawnWith()[1]).toBe(jsCall("render", PAGED, { p1: { page: "plan" } }));
    });

    it("keeps the requested page and part until the viewer can draw them", async () => {
      const go = { postId: "p1", place: { page: "sharing", part: "rules" }, how: "replace" as const };
      await render(<PostWebView {...setup()} posts={PAGED} go={go} />);
      await frames();
      await send({ type: "ready" });
      await send({ type: "error", message: "viewer not loaded" });
      await send({ type: "ready" });
      expect(drawnWith()[1]).toBe(jsCall("render", PAGED, { p1: go.place }));
    });

    it("opens the page asked for once, with the post when that isn't drawn yet", async () => {
      const go = { postId: "p1", place: { page: "sharing", part: "rules" }, how: "push" as const };
      const { p, rerender, unmount } = await shown();
      await rerender(<PostWebView {...p} go={go} />);
      expect(mockInject).toHaveBeenLastCalledWith(jsCall("openPage", "p1", go.place, "push"));
      const calls = mockInject.mock.calls.length;
      await rerender(<PostWebView {...p} posts={again()} go={go} />);
      expect(mockInject.mock.calls).toHaveLength(calls);
      await unmount();
      mockInject.mockReset();
      await render(<PostWebView {...p} go={go} />);
      await frames();
      await send({ type: "ready" });
      expect(drawnWith()).toEqual([jsCall("render", PAGED, { p1: go.place })]);
    });
  });

  const question: HostQuestion = {
    id: "q1",
    at: { attachment: 0, block: "goal" },
    head: "Claude Code asks",
    html: "<p>Which?</p>",
    open: true,
    choices: [],
    buttons: [],
  };
  it("does not resend unchanged decorations on a live update, but restores them on reload", async () => {
    const p = setup();
    const trace = renderTrace("PostWebView", () => mockInject.mock.calls.map(([js]) => String(js).split("__cz.")[1]!.split("(")[0]!));
    const page = (look: "light" | "dark") =>
      trace.wrap(
        <AppearanceContext.Provider value={look}>
          <PostWebView
            {...p}
            posts={[...POSTS]}
            markers={{ p1: [...MARKERS.p1!] }}
            questions={[{ ...question }]}
            comments={{ postId: "p1", write: true, counts: {} }}
          />
        </AppearanceContext.Provider>,
      );
    const { rerender } = await render(page("light"));
    await frames();
    await send({ type: "ready" });
    trace.step("open viewer", 3, ["screen", "leaveFullScreen", "comments", "render", "markers", "cancelPick", "questions"]);
    await rerender(page("light"));
    trace.step("live echo", 1);
    await rerender(page("dark"));
    trace.step("dark", 1, ["look"]);
    await send({ type: "ready" });
    trace.step("reload", 1, ["look", "screen", "comments", "render", "markers", "cancelPick", "questions"]);
  });

  it("gives the page the questions after the post they belong to, and again only when they change", async () => {
    const props = { ...setup(), questions: [question], onUnplaced: jest.fn(), onQuestion: jest.fn() };
    const { rerender } = await render(<PostWebView {...props} />);
    await frames();
    await send({ type: "ready" });
    const calls = () => mockInject.mock.calls.map((c) => c[0]);
    const drawn = calls().indexOf(jsCall("render", POSTS));
    expect(drawn).toBeGreaterThanOrEqual(0);
    expect(calls().indexOf(jsCall("questions", "p1", [question], {}))).toBeGreaterThan(drawn);
    await rerender(<PostWebView {...props} />);
    expect(calls().filter((c) => String(c).includes(".questions("))).toHaveLength(1);
    await rerender(<PostWebView {...props} questions={[]} />);
    expect(mockInject).toHaveBeenLastCalledWith(jsCall("questions", "p1", [], {}));
    await send({ type: "unplaced", postId: "p1", ids: ["q1"] });
    await send({ type: "unplaced", postId: "p0", ids: [] });
    expect(props.onUnplaced.mock.calls).toEqual([[["q1"]]]);
    await send({ type: "question", id: "q1", act: "choose", choice: 1 });
    expect(props.onQuestion).toHaveBeenCalledWith("q1", "choose", 1);
  });
  it("asks the page where a question is, each time it is looked for", async () => {
    const props = { ...setup(), questions: [question], onWhere: jest.fn() };
    const { rerender } = await render(<PostWebView {...props} find={{ id: "q1" }} />);
    await frames();
    await send({ type: "ready" });
    await rerender(<PostWebView {...props} find={{ id: "q1" }} />);
    expect(mockInject.mock.calls.filter((c) => c[0] === jsCall("where", "q1"))).toHaveLength(2);
    await send({ type: "where", id: "q1", px: 420 });
    expect(props.onWhere).toHaveBeenCalledWith("q1", 420);
  });
  it("sends no questions to a page that never had any", async () => {
    await render(<PostWebView {...setup()} questions={[]} />);
    await frames();
    await send({ type: "ready" });
    expect(mockInject.mock.calls.some((c) => String(c[0]).includes(".questions("))).toBe(false);
  });
});
