import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { createRef } from "react";
import { Linking } from "react-native";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { jsCall, type HostMarker, type HostPost } from "../../lib/bridge";
import { PostWebView, type PostWebViewHandle } from "./PostWebView";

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

const POSTS: HostPost[] = [{ id: "p1", title: "First draft", summary_html: "<p>The &amp; cut</p>", attachments: [] }];
const MARKERS: Record<string, HostMarker[]> = { p1: [{ id: "r1", spot: { attachment: 0 }, label: "1" }] };
const SHA = "a".repeat(64);

function setup() {
  const props = {
    serverUrl: "https://cadenza.test",
    posts: POSTS,
    markers: MARKERS,
    resolveFile: jest.fn<(sha256: string) => Promise<string>>(async () => "https://files.test/a"),
    onSpot: jest.fn(),
    onMarker: jest.fn(),
  };
  return props;
}

/** Lets the WebView mount: it waits two frames. */
const frames = () => act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
const post = (msg: unknown) => fireEvent(screen.getByTestId("webview"), "message", { nativeEvent: { data: JSON.stringify(msg) } });
/** A message from the host page, which signs each one with the bridge key. */
const send = (msg: object) => post({ ...msg, k: "test-key" });

beforeEach(() => {
  mockInject.mockReset();
});

describe("PostWebView", () => {
  it("shows post titles natively until the viewer is ready, then hands it the posts and markers", async () => {
    await render(<PostWebView {...setup()} />);
    expect(screen.getByText("First draft")).toBeTruthy();
    expect(screen.getByText("The & cut")).toBeTruthy();
    expect(screen.queryByTestId("webview")).toBeNull();
    await frames();
    const web = screen.getByTestId("webview");
    expect(web.props.source).toEqual(expect.objectContaining({ baseUrl: "https://cadenza.test" }));
    expect(web.props.domStorageEnabled).toBe(false);
    expect(web.props.allowFileAccess).toBe(false);
    await send({ type: "ready" });
    expect(screen.queryByText("First draft")).toBeNull();
    expect(mockInject).toHaveBeenCalledWith(jsCall("render", POSTS));
    expect(mockInject).toHaveBeenCalledWith(jsCall("markers", "p1", MARKERS.p1));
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
  it("loads only the host page; links open outside the viewer", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await render(<PostWebView {...setup()} />);
    await frames();
    const should = screen.getByTestId("webview").props.onShouldStartLoadWithRequest as (r: object) => boolean;
    expect(should({ url: "about:blank", isTopFrame: true })).toBe(true);
    expect(should({ url: "https://cadenza.test/", isTopFrame: true })).toBe(true);
    expect(should({ url: "https://evil.test/", isTopFrame: true })).toBe(false);
    expect(open).toHaveBeenCalledWith("https://evil.test/");
    expect(should({ url: "https://frame.test/", isTopFrame: false })).toBe(false);
    expect(should({ url: "file:///etc/passwd", isTopFrame: true })).toBe(false);
    expect(open).toHaveBeenCalledTimes(1);
    open.mockRestore();
  });
  it("pick and cancelPick ask the viewer", async () => {
    const ref = createRef<PostWebViewHandle>();
    await render(<PostWebView {...setup()} ref={ref} />);
    await frames();
    ref.current?.pick("p1");
    ref.current?.cancelPick();
    expect(mockInject).toHaveBeenCalledWith(jsCall("pick", "p1"));
    expect(mockInject).toHaveBeenCalledWith(jsCall("cancelPick"));
  });
});
