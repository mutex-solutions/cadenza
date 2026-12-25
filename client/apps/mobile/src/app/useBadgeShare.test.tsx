import { describe, expect, it, jest } from "@jest/globals";
import { act, render, waitFor } from "@testing-library/react-native";
import { AppState } from "react-native";
import type { Source, SourcesLibraryStore } from "@cadenza/app-state";
import { Text } from "../ui/Text";
import type { SourceStore } from "../lib/sourceStore";
import type { SourceConn } from "./connections";
import { useBadgeShare } from "./useBadgeShare";

const calls = new Map<string, jest.Mock<(...args: unknown[]) => Promise<undefined>>>();

function conn(id: string, signedIn: boolean): SourceConn {
  const source: Source = { id, name: id, url: `https://${id}.example`, addedAt: 0 };
  const call = jest.fn(async (..._args: unknown[]) => undefined);
  calls.set(id, call);
  return {
    source,
    signedIn,
    client: { call } as unknown as SourceConn["client"],
    sync: {} as SourceConn["sync"],
    files: {} as SourceConn["files"],
    viewer: {} as SourceConn["viewer"],
    thumbs: {} as SourceConn["thumbs"],
    drafts: {} as SourceConn["drafts"],
  };
}

function libraryOf(counts: Record<string, number>) {
  let listener = () => undefined as void;
  let state = { allLibs: [] as { source: { id: string }; counts: { needs_you: number } }[] };
  const set = (c: Record<string, number>) => {
    state = { allLibs: Object.entries(c).map(([id, n]) => ({ source: { id }, counts: { needs_you: n } })) };
  };
  set(counts);
  const store = {
    getState: () => state,
    subscribe: (f: () => void) => ((listener = f), () => undefined),
  } as unknown as SourcesLibraryStore;
  return { store, change: (c: Record<string, number>) => (set(c), listener()) };
}

function Probe(props: { conns: Record<string, SourceConn>; library: SourcesLibraryStore; store: SourceStore }) {
  useBadgeShare(props.conns, props.library, props.store);
  return <Text>ready</Text>;
}

const store = {
  getDevice: jest.fn(async (id: string) => (id === "local" || id === "public" ? { deviceId: `d_${id}` } : null)),
} as unknown as SourceStore;

describe("useBadgeShare", () => {
  it("tells each signed-in source what needs you on the other sources, and again when counts change", async () => {
    jest.spyOn(AppState, "addEventListener").mockImplementation(() => ({ remove: jest.fn() }) as never);
    const local = conn("local", true);
    const pub = conn("public", true);
    const off = conn("off", false);
    const [localCall, pubCall, offCall] = ["local", "public", "off"].map((id) => calls.get(id)!);
    const lib = libraryOf({ local: 5, public: 4, off: 9 });
    await render(<Probe conns={{ local, public: pub, off }} library={lib.store} store={store} />);
    await waitFor(() => expect(pubCall).toHaveBeenCalledWith("device-badge", { params: { id: "d_public" }, body: { others: 5 } }));
    expect(localCall).toHaveBeenCalledWith("device-badge", { params: { id: "d_local" }, body: { others: 4 } });
    expect(offCall).not.toHaveBeenCalled();

    await act(async () => {
      lib.change({ local: 6, public: 4, off: 9 });
      await Promise.resolve();
    });
    await waitFor(() => expect(pubCall).toHaveBeenLastCalledWith("device-badge", { params: { id: "d_public" }, body: { others: 6 } }));
    expect(localCall).toHaveBeenCalledTimes(1);
  });
});
