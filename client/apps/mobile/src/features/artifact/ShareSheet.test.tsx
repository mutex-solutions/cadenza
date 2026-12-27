import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import type { Shell } from "../../app/shell";
import { shareDestKey } from "../../lib/storeKeys";
import { secureStore } from "../../native/secureStore";
import { fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { ShareSheet } from "./ShareSheet";
import { screenReaderProblems } from "../../test/a11y";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));
const mockStore = new Map<string, string>();
jest.mock("../../native/secureStore", () => ({
  secureStore: {
    getItemAsync: jest.fn(async (k: string) => mockStore.get(k) ?? null),
    setItemAsync: jest.fn(async (k: string, v: string) => {
      mockStore.set(k, v);
    }),
  },
}));
beforeEach(() => mockStore.clear());

const HOSTED: ShareHost = {
  id: "h1",
  name: "Mutex",
  url: "https://cadenza.mutex.solutions",
  agents_may_publish: false,
  publishes: true,
  copies: [],
  created_at: 0,
};
const COPY: SentCopy = {
  id: "c1",
  artifact_id: "t1",
  title: "Plan",
  audience: "public",
  host_id: "h1",
  host: "Mutex",
  link: "https://cadenza.mutex.solutions/p/plan",
  version: 1,
  behind: 2,
  sync: "manual",
  state: "live",
  created_at: 0,
  updated_at: 0,
};
const PENDING = { id: "cs_1", code: "KQ7-4XM", confirm_url: "https://cadenza.mutex.solutions/connect", expires: 0, status: "pending" };

/** A shell whose source "src1" is called Home. */
function homeShell() {
  const shell = fakeShell();
  const list = [{ id: "src1", name: "Home", url: "https://cadenza.test", addedAt: 0 }];
  return { ...shell, sources: { ...shell.sources, list } as Shell["sources"] };
}

function setup(hosts: ShareHost[], copies: SentCopy[] = [], version: object = { mode: "local" }) {
  const state = { hosts };
  const client = fakeClient({
    "share-hosts": () => ({ hosts: state.hosts }),
    "artifact-copies": () => ({ copies }),
    version: () => version,
    "share-host-here": () => ({ ...HOSTED, id: "h9", url: "https://cadenza.test" }),
    "copy-publish": () => ({}),
    "copy-send": () => ({}),
    people: () => ({}),
    "connection-start": () => PENDING,
    "connection-status": () => {
      state.hosts = [HOSTED];
      return { ...PENDING, status: "connected", host_id: "h1" };
    },
  });
  return { client, shell: homeShell() };
}

describe("ShareSheet", () => {
  it("asks where the link should live and offers the private link on this source by name", async () => {
    const s = setup([HOSTED]);
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    expect(await screen.findByRole("header", { name: "Share “Plan”" })).toBeTruthy();
    // The private link is among them.
    expect(screen.getByRole("header", { name: "Links" })).toBeTruthy();
    expect(screen.getByText("Link on Home")).toBeTruthy();
    expect(screen.getByText("Only you can open it, signed in to Home. No copy is made.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Copy: Link on Home" }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith(expect.stringContaining("cadenza.test"));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Link copied"));
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says that it loads, with the private link and no Publish over it", async () => {
    const s = setup([HOSTED]);
    const { client } = s;
    const answer = client.call.getMockImplementation();
    client.call.mockImplementation((name, o) => (name === "artifact-copies" ? new Promise(() => undefined) : answer!(name, o)));
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    expect(screen.getByText("Loading…")).toBeTruthy();
    expect(screen.queryByText("Publish")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Copy: Link for people with access" }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith(expect.stringContaining("/a/t1"));
  });

  it("names Cadenza Hosted with its address and creates the public link there", async () => {
    const s = setup([HOSTED]);
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    expect(await screen.findByText("Publish on Cadenza Hosted")).toBeTruthy();
    expect(screen.getByText("cadenza.mutex.solutions")).toBeTruthy();
    expect(screen.queryByText(/This server|Mutex/)).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Publish on Cadenza Hosted" }));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-publish", { params: { id: "t1" }, body: { host_id: "h1", sync: false } }),
    );
  });

  it("shows one card for a link: where the copy lives, one Keep up to date, Update to version and Unpublish", async () => {
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, setup([HOSTED], [COPY]));
    expect(
      await screen.findByText(
        "A public page is on Cadenza Hosted (cadenza.mutex.solutions). Anyone with the link can view it without signing in.",
      ),
    ).toBeTruthy();
    expect(screen.getByText("cadenza.mutex.solutions/p/plan")).toBeTruthy();
    expect(screen.getByText("version 1 · 2 versions behind")).toBeTruthy();
    expect(screen.getAllByText("Keep up to date")).toHaveLength(1);
    expect(screen.getAllByRole("switch")).toHaveLength(1);
    expect(screen.getByText("Update to version 3")).toBeTruthy();
    expect(screen.getByText("Unpublish")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Publish on/ })).toBeNull();
  });

  it("refreshes an open Share sheet when a copy is removed elsewhere", async () => {
    const copies = [COPY];
    const s = setup([HOSTED], copies);
    const sync = fakeSync();
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, { ...s, sync });
    expect(await screen.findByText("Unpublish")).toBeTruthy();
    copies[0] = { ...COPY, state: "removed" };
    await act(async () => sync.onChange.mock.calls[0]?.[0]({ seq: 1, at: 1, kind: "copy.changed", thread: "t1" }));
    expect(s.client.call.mock.calls.filter(([name]) => name === "artifact-copies")).toHaveLength(2);
    expect(await screen.findByRole("button", { name: "Publish on Cadenza Hosted" })).toBeTruthy();
    expect(screen.queryByText("Unpublish")).toBeNull();
  });

  it("starts on the place used last on this phone, and remembers where the next link is made", async () => {
    const s = setup([HOSTED]);
    const first = await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    await screen.findByText("Publish on Cadenza Hosted");
    expect(screen.queryByText("Last used")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Copy: Link on Home" }));
    await waitFor(() => expect(secureStore.setItemAsync).toHaveBeenCalledWith(shareDestKey("src1"), "private"));
    await first.unmount();
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    expect(await screen.findByText("Last used")).toBeTruthy();
    await fireEvent.press(await screen.findByRole("button", { name: "Publish on Cadenza Hosted" }));
    await waitFor(() => expect(secureStore.setItemAsync).toHaveBeenCalledWith(shareDestKey("src1"), "cadenza.mutex.solutions"));
  });

  it("with nowhere public, connects Cadenza Hosted from the sheet and then offers the link there", async () => {
    const s = setup([]);
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} pollMs={5} />, s);
    await fireEvent.press(await screen.findByRole("button", { name: "Publish: Connect Cadenza Hosted" }));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("connection-start", { body: { url: "https://cadenza.mutex.solutions" } }),
    );
    expect(await screen.findByText("Publish on Cadenza Hosted")).toBeTruthy();
    expect(s.shell.toast).toHaveBeenCalledWith("Connected");
  });

  it("never offers Cadenza Hosted where the operator turned it off", async () => {
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, setup([], [], { mode: "local", hosted_off: true }));
    expect(await screen.findByRole("button", { name: "Publish: Connect a source" })).toBeTruthy();
    expect(screen.queryByText(/Cadenza Hosted/)).toBeNull();
  });

  it("makes the first public link on a Public source on the source itself", async () => {
    const s = setup([], [], { mode: "public" });
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    await fireEvent.press(await screen.findByRole("button", { name: "Publish on Home" }));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-publish", { params: { id: "t1" }, body: { host_id: "h9", sync: false } }),
    );
  });

  it("says on a home server that nobody else is there, before an address is typed", async () => {
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, setup([]));
    expect(await screen.findByText(/^Home is for one person: you\./)).toBeTruthy();
    expect(screen.queryByTestId("share-to")).toBeNull();
  });

  it("sends to a person in its own section", async () => {
    const s = setup([], [], { mode: "public" });
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    expect(await screen.findByRole("header", { name: "Send a copy" })).toBeTruthy();
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-send", { params: { id: "t1" }, body: { to: "@mai", send_id: expect.any(String) } }),
    );
  });

  it("says why when it can't load, and still offers the private link", async () => {
    const client = fakeClient({});
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, { client, shell: homeShell() });
    expect(await screen.findByTestId("share-load-error")).toBeTruthy();
    expect(screen.getByText("Try again")).toBeTruthy();
    // As while it loads: nothing turns into the older sheet.
    expect(screen.getByText("Link for people with access")).toBeTruthy();
    expect(screen.queryByRole("header", { name: "Links" })).toBeNull();
  });

  it("renders nothing without an artifact", async () => {
    await renderInApp(<ShareSheet id={null} title="" onClose={jest.fn()} />, setup([]));
    expect(screen.queryByTestId("share-sheet")).toBeNull();
  });
});

describe("ShareSheet for a version with pages", () => {
  it("says that every page is shared, and copies the link of the page on screen", async () => {
    const s = setup([HOSTED]);
    await renderInApp(
      <ShareSheet
        id="t1"
        title="Plan"
        note="All 9 pages are shared, including collapsed parts."
        linkQuery="?post=p_1&page=plan"
        onClose={jest.fn()}
      />,
      s,
    );
    expect(screen.getByText("All 9 pages are shared, including collapsed parts.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Copy: Link on Home" }));
    expect(Clipboard.setStringAsync).toHaveBeenLastCalledWith(expect.stringMatching(/\/a\/t1\?post=p_1&page=plan$/));
  });

  it("shares the version it was opened on, and doesn't keep an older one up to date", async () => {
    const s = setup([HOSTED]);
    await renderInApp(<ShareSheet id="t1" title="Plan" version={1} latest={2} onClose={jest.fn()} />, s);
    expect(screen.getByText("Version 1 of 2")).toBeTruthy();
    await fireEvent.press(await screen.findByRole("button", { name: /^Publish on/ }));
    expect(s.client.call).toHaveBeenCalledWith("copy-publish", {
      params: { id: "t1" },
      body: expect.objectContaining({ version: 1, sync: false }),
    });
  });
});
