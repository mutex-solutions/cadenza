import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient, renderInApp } from "../../test/artifact";
import { screenReaderOn } from "../../test/reader";
import { SharedCopyScreen } from "./SharedCopyScreen";

const mockInject = jest.fn();
jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  return {
    WebView: (props: { ref?: React.Ref<unknown> }) => {
      React.useImperativeHandle(props.ref, () => ({ injectJavaScript: mockInject }));
      return React.createElement(View, { ...props, ref: undefined, testID: "webview" });
    },
  };
});
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const SHA = "a".repeat(64);
const item = {
  id: "c1",
  from: { id: "o1", handle: "mai", name: "Mai" },
  state: "accepted",
  kind: "document",
  title: "Đà Nẵng team trip",
  version: 2,
  link: "https://cadenza.test/s/trip1234",
};
const copy = {
  item,
  content: {
    title: "Đà Nẵng team trip",
    kind: "document",
    author: "owner",
    version: 2,
    post: { id: "p1", seq: 1, title: "Trip", summary_html: "<p>Three days</p>", attachments: [], created_at: 1 },
  },
};
const says = (m: object) =>
  fireEvent(screen.getByTestId("webview"), "message", { nativeEvent: { data: JSON.stringify({ ...m, k: "test-key" }) } });

describe("SharedCopyScreen", () => {
  it("moves a screen reader to the copy's title once it is there", async () => {
    const reader = screenReaderOn();
    const client = fakeClient({ shared: () => ({ items: [item] }), "shared-copy": () => copy });
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client });
    await screen.findByRole("header", { name: item.title });
    expect(await reader.focused()).toEqual([item.title]);
    reader.off();
  });
  it("reports the copy with a reason, and says when the server is too old to take one", async () => {
    let old = true;
    const client = fakeClient({
      shared: () => ({ items: [item] }),
      "shared-copy": () => copy,
      "shared-report": () => {
        if (old) throw new ApiError("not_found", "no such API call: POST /api/v1/shared/c1/report", 404);
        return undefined;
      },
    });
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client });
    await fireEvent.press(await screen.findByRole("button", { name: "Report" }));
    await fireEvent.changeText(screen.getByTestId("report-why"), " rude ");
    await fireEvent.press(screen.getByTestId("report-send"));
    expect(await screen.findByText(/too old to take reports/)).toBeTruthy();
    old = false;
    await fireEvent.press(screen.getByTestId("report-send"));
    await waitFor(() => expect(screen.queryByTestId("report-why")).toBeNull());
    expect(client.call).toHaveBeenLastCalledWith("shared-report", { params: { id: "c1" }, body: { reason: "rude" } });
  });

  it("shows the copy its link names, and gets its files, with the phone's own sign-in", async () => {
    const client = fakeClient({
      shared: () => ({ items: [{ ...item, id: "c0", link: "https://cadenza.test/s/other123" }, item] }),
      "shared-copy": () => copy,
      "shared-file": () => ({ url: "https://files.test/pic", expires: 1 }),
    });
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client });
    expect(await screen.findByRole("header", { name: "Đà Nẵng team trip" })).toBeTruthy();
    expect(client.call).toHaveBeenCalledWith("shared-copy", { params: { id: "c1" } });
    expect(screen.getByText("From Mai · Read-only · v2")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await says({ type: "ready" });
    expect(mockInject.mock.calls.some(([js]) => String(js).includes("Three days"))).toBe(true);
    await says({ type: "resolve", id: 7, sha256: SHA });
    expect(client.call).toHaveBeenCalledWith("shared-file", { params: { id: "c1", sha256: SHA } });
    await waitFor(() => expect(mockInject.mock.calls.some(([js]) => String(js).includes("https://files.test/pic"))).toBe(true));
  });

  it("says when nothing at the link is shared with you", async () => {
    const client = fakeClient({ shared: () => ({ items: [{ ...item, state: "request", title: undefined, link: undefined }] }) });
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client });
    expect(await screen.findByText(/accept it in your library first/)).toBeTruthy();
  });

  it("offers to try again when the source can't be reached, and Back leaves", async () => {
    let up = false;
    const client = fakeClient({
      shared: () => {
        if (!up) throw new ApiError("offline", "Can't reach the Cadenza server. Check your connection.", 0);
        return { items: [item] };
      },
      "shared-copy": () => copy,
    });
    const onBack = jest.fn();
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={onBack} />, { client });
    expect((await screen.findByText(/Can't reach the Cadenza server/)).props.accessibilityLiveRegion).toBe("polite");
    up = true;
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("header", { name: "Đà Nẵng team trip" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("back"));
    expect(onBack).toHaveBeenCalled();
  });

  it("opens a copy with pages on its link's page, scrolls it and steps Back inside it before leaving", async () => {
    const pages = [
      { id: "start", title: "Review", slots: [] },
      { id: "plan", title: "Plan", slots: [] },
    ];
    const post = { ...copy.content.post, attachments: [{ index: 0, data: { slots: [], pages } }] };
    const client = fakeClient({
      shared: () => ({ items: [item] }),
      "shared-copy": () => ({ ...copy, content: { ...copy.content, post } }),
    });
    const onBack = jest.fn();
    mockInject.mockReset();
    await renderInApp(<SharedCopyScreen slug="trip1234" place={{ page: "plan" }} onBack={onBack} />, { client });
    await screen.findByRole("header", { name: "Đà Nẵng team trip" });
    await act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await says({ type: "ready" });
    expect(mockInject.mock.calls.some(([js]) => String(js).includes('{"p1":{"page":"plan"}}'))).toBe(true);

    await fireEvent.scroll(screen.getByTestId("shared-copy"), { nativeEvent: { contentOffset: { y: 4000 } } });
    expect(mockInject).toHaveBeenLastCalledWith("window.__cz&&window.__cz.scrolled(4000);true;");
    await says({ type: "page", postId: "p1", page: "plan", depth: 1 });
    expect(screen.getByLabelText("Page 2 of 2")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("back"));
    expect(mockInject).toHaveBeenLastCalledWith('window.__cz&&window.__cz.pageBack("p1");true;');
    expect(onBack).not.toHaveBeenCalled();
    await says({ type: "page", postId: "p1", page: "start", depth: 0 });
    await fireEvent.press(screen.getByTestId("back"));
    expect(onBack).toHaveBeenCalledTimes(1);
  });
});
