import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError, type SyncEngine } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient, fakeSync, inApp, renderInApp } from "../../test/artifact";
import { screenReaderOn } from "../../test/reader";
import { jsCall } from "../../lib/bridge";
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
    post: { id: "p1", seq: 1, title: "Trip", lang: "vi", summary_html: "<p>Three days</p>", attachments: [], created_at: 1 },
  },
};
const says = (m: object) =>
  fireEvent(screen.getByTestId("webview"), "message", { nativeEvent: { data: JSON.stringify({ ...m, k: "test-key" }) } });

describe("SharedCopyScreen", () => {
  // Every file is where its link says.
  beforeEach(() => void jest.spyOn(globalThis, "fetch").mockImplementation(async () => new Response("x", { status: 206 })));
  afterEach(() => void jest.restoreAllMocks());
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
    expect(await screen.findByText(/Reporting requires a server update/)).toBeTruthy();
    old = false;
    await fireEvent.press(screen.getByTestId("report-send"));
    await waitFor(() => expect(screen.queryByTestId("report-why")).toBeNull());
    expect(client.call).toHaveBeenLastCalledWith("shared-report", { params: { id: "c1" }, body: { reason: "rude", version: 2 } });
  });

  it("takes a reason of 1,000 characters of any kind, and with one more says so and sends nothing", async () => {
    const client = fakeClient({ shared: () => ({ items: [item] }), "shared-copy": () => copy, "shared-report": () => undefined });
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client });
    await fireEvent.press(await screen.findByRole("button", { name: "Report" }));
    expect(screen.getByTestId("report-why").props.maxLength).toBeUndefined(); // it would cut, and count some characters twice
    await fireEvent.changeText(screen.getByTestId("report-why"), "𠀀".repeat(1001));
    expect(screen.getByText(/1,001 of 1,000 characters\./)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("report-send"));
    expect(client.call).not.toHaveBeenCalledWith("shared-report", expect.anything());
    await fireEvent.changeText(screen.getByTestId("report-why"), "𠀀".repeat(1000));
    await fireEvent.press(screen.getByTestId("report-send"));
    await waitFor(() => expect(screen.queryByTestId("report-why")).toBeNull());
    expect(client.call).toHaveBeenLastCalledWith("shared-report", {
      params: { id: "c1" },
      body: { reason: "𠀀".repeat(1000), version: 2 },
    });
  });

  it("takes the copy out of the library and goes back, on a source that can", async () => {
    let fail = true;
    const client = fakeClient({
      version: () => ({ features: ["remove-received"] }),
      shared: () => ({ items: [item] }),
      "shared-copy": () => copy,
      "shared-remove": () => {
        if (fail) throw new ApiError("internal", "try later", 500);
        return undefined;
      },
    });
    const onBack = jest.fn();
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={onBack} />, { client });
    await fireEvent.press(await screen.findByRole("button", { name: "Remove from my library" }));
    await waitFor(() => expect(client.call).toHaveBeenLastCalledWith("shared-remove", { params: { id: "c1" } }));
    expect(onBack).not.toHaveBeenCalled();
    fail = false;
    await fireEvent.press(screen.getByRole("button", { name: "Remove from my library" }));
    await waitFor(() => expect(onBack).toHaveBeenCalledTimes(1));
  });

  it("offers no Remove on a source that can't", async () => {
    const client = fakeClient({ version: () => ({ features: [] }), shared: () => ({ items: [item] }), "shared-copy": () => copy });
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client });
    await screen.findByRole("button", { name: "Report" });
    await waitFor(() => expect(client.call).toHaveBeenCalledWith("version"));
    expect(screen.queryByRole("button", { name: "Remove from my library" })).toBeNull();
  });

  it("shows the copy its link names, and gets its files, with the phone's own sign-in", async () => {
    const attachments = [{ index: 0, file: { sha256: SHA, size: 1, name: "a.pdf", type: "application/pdf" } }];
    const withFile = { ...copy, content: { ...copy.content, post: { ...copy.content.post, attachments } } };
    const client = fakeClient({
      shared: () => ({ items: [{ ...item, id: "c0", link: "https://cadenza.test/s/other123" }, item] }),
      "shared-copy": () => withFile,
      "shared-file": () => ({ url: "https://files.test/pic", expires: 1 }),
    });
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client });
    expect(await screen.findByRole("header", { name: "Đà Nẵng team trip" })).toBeTruthy();
    expect(client.call).toHaveBeenCalledWith("shared-copy", { params: { id: "c1" } });
    expect(screen.getByText("From Mai · version 2 · read-only")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await says({ type: "ready" });
    expect(mockInject.mock.calls.some(([js]) => String(js).includes("Three days"))).toBe(true);
    // A comment on a picture of the copy would reach nobody, so the page is told of no reader.
    expect(mockInject).toHaveBeenCalledWith(
      jsCall("render", [{ id: "p1", title: "Trip", lang: "vi", summary_html: "<p>Three days</p>", attachments, staticBlocks: true }]),
    );
    await says({ type: "resolve", id: 7, sha256: SHA });
    expect(client.call).toHaveBeenCalledWith("shared-file", { params: { id: "c1", sha256: SHA } });
    await waitFor(() => expect(mockInject.mock.calls.some(([js]) => String(js).includes("https://files.test/pic"))).toBe(true));
  });

  it("gives the page no file from a place the source says it has none at", async () => {
    const attachments = [{ index: 0, file: { sha256: SHA, size: 1, name: "a.pdf", type: "application/pdf" } }];
    const withFile = { ...copy, content: { ...copy.content, post: { ...copy.content.post, attachments } } };
    const client = fakeClient({
      version: () => ({ links_at: { files: ["https://files.test"], pages: [] } }),
      shared: () => ({ items: [item] }),
      "shared-copy": () => withFile,
      "shared-file": () => ({ url: "https://other.test/pic", expires: 1 }),
    });
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client });
    await screen.findByRole("header", { name: "Đà Nẵng team trip" });
    await act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await says({ type: "ready" });
    await says({ type: "resolve", id: 7, sha256: SHA });
    await waitFor(() => expect(client.call).toHaveBeenCalledWith("shared-file", { params: { id: "c1", sha256: SHA } }));
    await act(async () => new Promise<void>((done) => setTimeout(done, 0)));
    expect(mockInject.mock.calls.some(([js]) => String(js).includes("other.test"))).toBe(false);
  });

  it("says when nothing at the link is shared with you", async () => {
    const client = fakeClient({ shared: () => ({ items: [{ ...item, state: "request", title: undefined, link: undefined }] }) });
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client });
    expect(await screen.findByText(/accept it in your library first/)).toBeTruthy();
  });

  it("drops the copy as soon as it is taken back or hidden, and shows it again when it is back", async () => {
    let there = true;
    let tell: Parameters<SyncEngine["onChange"]>[0] = () => undefined;
    const sync = fakeSync();
    sync.onChange.mockImplementation((f) => {
      tell = f;
      return () => undefined;
    });
    const client = fakeClient({ shared: () => ({ items: there ? [item] : [] }), "shared-copy": () => copy });
    const event = (kind: string, ref: string) => act(async () => tell({ seq: 1, kind, ref, at: 1 }));
    await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client, sync });
    const title = { name: "Đà Nẵng team trip" };
    await screen.findByRole("header", title);

    there = false;
    await event("shared.changed", "c_other");
    expect(screen.getByRole("header", title)).toBeTruthy();
    for (const kind of ["shared.changed", "copy.taken_back"]) {
      there = false;
      await event(kind, "c1");
      expect(await screen.findByText(/Nothing at this link/)).toBeTruthy();
      expect(screen.queryByRole("header", title)).toBeNull();
      there = true;
      await event("shared.changed", "c1");
      expect(await screen.findByRole("header", title)).toBeTruthy();
    }
    there = false; // while the phone was away
    await act(async () => tell());
    await waitFor(() => expect(screen.queryByRole("header", title)).toBeNull());
  });

  it.each(["shared.changed", "copy.taken_back"])(
    "never shows an answer from before %s, also before it knows the copy's id",
    async (kind) => {
      let there = true;
      let tell: Parameters<SyncEngine["onChange"]>[0] = () => undefined;
      const sync = fakeSync();
      sync.onChange.mockImplementation((f) => {
        tell = f;
        return () => undefined;
      });
      let answer: (c: typeof copy) => void = () => undefined;
      const slow = new Promise<typeof copy>((done) => (answer = done));
      const client = fakeClient({ shared: () => ({ items: there ? [item] : [] }), "shared-copy": () => slow });
      await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client, sync });
      await waitFor(() => expect(client.call).toHaveBeenCalledWith("shared-copy", { params: { id: "c1" } }));

      there = false;
      await act(async () => tell({ seq: 1, kind, ref: "c1", at: 1 }));
      await act(async () => answer(copy));
      expect(await screen.findByText(/Nothing at this link/)).toBeTruthy();
      expect(screen.queryByRole("header", { name: "Đà Nẵng team trip" })).toBeNull();
    },
  );

  it("follows the copy of another link opened on the same screen", async () => {
    const other = { ...item, id: "c2", title: "Huế", link: "https://cadenza.test/s/other123" };
    let there = true;
    let tell: Parameters<SyncEngine["onChange"]>[0] = () => undefined;
    const sync = fakeSync();
    sync.onChange.mockImplementation((f) => {
      tell = f;
      return () => undefined;
    });
    let answer: (c: typeof copy) => void = () => undefined;
    const slow = new Promise<typeof copy>((done) => (answer = done));
    const client = fakeClient({
      shared: () => ({ items: there ? [item, other] : [item] }),
      "shared-copy": (o) => ((o as { params: { id: string } }).params.id === "c1" ? copy : slow),
    });
    const view = await renderInApp(<SharedCopyScreen slug="trip1234" onBack={jest.fn()} />, { client, sync });
    await screen.findByRole("header", { name: "Đà Nẵng team trip" });
    await view.rerender(inApp(<SharedCopyScreen slug="other123" onBack={jest.fn()} />, { client, sync }));
    await waitFor(() => expect(client.call).toHaveBeenCalledWith("shared-copy", { params: { id: "c2" } }));

    there = false;
    await act(async () => tell({ seq: 1, kind: "shared.changed", ref: "c2", at: 1 }));
    await act(async () => answer({ item: other, content: { ...copy.content, title: "Huế" } }));
    expect(await screen.findByText(/Nothing at this link/)).toBeTruthy();
    expect(screen.queryByRole("header", { name: "Huế" })).toBeNull();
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
