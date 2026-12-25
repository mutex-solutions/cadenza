import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, render, waitFor } from "@testing-library/react-native";
import { AppState } from "react-native";
import { Text } from "../ui/Text";
import type { Source } from "@cadenza/app-state";
import type { SourceStore } from "../lib/sourceStore";
import { ensureNotifications } from "../native/notifications";
import type { SourceConn } from "./connections";
import { useNotificationRenewal } from "./useNotificationRenewal";

jest.mock("../native/notifications", () => ({ ensureNotifications: jest.fn(async () => undefined) }));

function conn(id: string, signedIn: boolean): SourceConn {
  const source: Source = { id, name: id, url: `https://${id}.example`, addedAt: 0 };
  return {
    source,
    signedIn,
    client: { call: jest.fn() } as unknown as SourceConn["client"],
    sync: {} as SourceConn["sync"],
    files: {} as SourceConn["files"],
    viewer: {} as SourceConn["viewer"],
    thumbs: {} as SourceConn["thumbs"],
    drafts: {} as SourceConn["drafts"],
  };
}

function Probe(props: { conns: Record<string, SourceConn>; store: SourceStore }) {
  useNotificationRenewal(props.conns, props.store);
  return <Text>ready</Text>;
}

let listeners: ((state: string) => void)[] = [];

beforeEach(() => {
  jest.mocked(ensureNotifications).mockClear();
  listeners = [];
  jest.spyOn(AppState, "addEventListener").mockImplementation((_type, handler) => {
    listeners.push(handler as (state: string) => void);
    return { remove: jest.fn() } as unknown as ReturnType<typeof AppState.addEventListener>;
  });
});

const store = {
  getDevice: jest.fn(async () => null),
  setDevice: jest.fn(async () => undefined),
  clearDevice: jest.fn(async () => undefined),
} as unknown as SourceStore;

describe("useNotificationRenewal", () => {
  it("renews signed-in sources on app start, after sign-in and when the app becomes active", async () => {
    const a = conn("a", true);
    const b = conn("b", false);
    const { rerender } = await render(<Probe conns={{ a, b }} store={store} />);
    await waitFor(() => expect(ensureNotifications).toHaveBeenCalledTimes(1));
    expect(ensureNotifications).toHaveBeenCalledWith(a.client, expect.anything());
    const devices = jest.mocked(ensureNotifications).mock.calls[0]![1];
    await devices.get();
    expect(store.getDevice).toHaveBeenCalledWith("a");

    await act(async () => {
      listeners.forEach((listener) => listener("active"));
      await Promise.resolve();
    });
    await waitFor(() => expect(ensureNotifications).toHaveBeenCalledTimes(2));

    const c = conn("c", true);
    await act(async () => {
      rerender(<Probe conns={{ a, b, c }} store={store} />);
    });
    await waitFor(() => expect(ensureNotifications).toHaveBeenCalledTimes(4));
    expect(ensureNotifications).toHaveBeenCalledWith(c.client, expect.anything());
  });
});
