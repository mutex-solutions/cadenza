import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, render, waitFor } from "@testing-library/react-native";
import { AppState } from "react-native";
import { Text } from "../ui/Text";
import { heardFeatures, readVersion, type Source } from "@cadenza/app-state";
import { devicesOf, type SourceStore } from "../lib/sourceStore";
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
  signInOf: () => 0,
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
    await rerender(<Probe conns={{ a, b, c }} store={store} />);
    await waitFor(() => expect(ensureNotifications).toHaveBeenCalledTimes(4));
    expect(ensureNotifications).toHaveBeenCalledWith(c.client, expect.anything());
  });

  it("remembers a change to the key offer during an earlier renewal", async () => {
    const a = conn("a", true);
    const kept = { ...store, getDevice: async () => ({ deviceId: "d_a", keys: true as const }) };
    let finish!: () => void;
    jest.mocked(ensureNotifications).mockImplementationOnce(() => new Promise<void>((done) => (finish = done)));
    await render(<Probe conns={{ a }} store={kept} />);
    await act(async () => heardFeatures(a.client, []));
    expect(ensureNotifications).toHaveBeenCalledTimes(1);
    await act(async () => finish());
    expect(ensureNotifications).toHaveBeenCalledTimes(2);
  });

  it("renews once more after a change and back, and no more while renewing fails", async () => {
    const a = conn("a", true);
    const kept = { ...store, getDevice: async () => ({ deviceId: "d_a", keys: true as const }) };
    const fails = async (client: object) => {
      // Each renewal asks the source, which says the same again.
      heardFeatures(client, []);
      throw new Error("offline");
    };
    let finish!: () => void;
    jest
      .mocked(ensureNotifications)
      .mockImplementationOnce(() => new Promise<void>((done) => (finish = done)))
      .mockImplementationOnce(fails);
    await render(<Probe conns={{ a }} store={kept} />);
    await act(async () => {
      heardFeatures(a.client, []);
      heardFeatures(a.client, ["agent-keys-v3"]);
      heardFeatures(a.client, []);
      heardFeatures(a.client, []);
    });
    await act(async () => finish());
    expect(ensureNotifications).toHaveBeenCalledTimes(2);
  });

  it("does nothing after a renewal for a sign-in that is over", async () => {
    const a = conn("a", true);
    const kept = { ...store, getDevice: async () => ({ deviceId: "d_a", keys: true as const }) };
    let finish!: () => void;
    jest.mocked(ensureNotifications).mockImplementationOnce(() => new Promise<void>((done) => (finish = done)));
    const { rerender } = await render(<Probe conns={{ a }} store={kept} />);
    await act(async () => heardFeatures(a.client, []));
    await act(async () => rerender(<Probe conns={{ a: conn("a", false) }} store={kept} />));
    await act(async () => finish());
    expect(ensureNotifications).toHaveBeenCalledTimes(1);
  });

  it("renews nothing for a sign-in that ended while the phone read what it registered with", async () => {
    const a = conn("a", true);
    let read!: () => void;
    const saved = new Promise<void>((done) => (read = done));
    const kept = { ...store, getDevice: async () => saved.then(() => ({ deviceId: "d_a", keys: true as const })) };
    const { rerender } = await render(<Probe conns={{ a }} store={kept} />);
    await act(async () => heardFeatures(a.client, []));
    await act(async () => rerender(<Probe conns={{ a: conn("a", false) }} store={kept} />));
    await act(async () => read());
    expect(ensureNotifications).toHaveBeenCalledTimes(1);
  });

  it("renews nothing for an offer that is not known any more once the phone read what it registered with", async () => {
    const a = conn("a", true);
    jest.mocked(a.client.call).mockRejectedValue(new Error("offline"));
    let read!: () => void;
    const saved = new Promise<void>((done) => (read = done));
    const kept = { ...store, getDevice: async () => saved.then(() => ({ deviceId: "d_a" })) };
    await render(<Probe conns={{ a }} store={kept} />);
    await act(async () => heardFeatures(a.client, ["agent-keys-v3"]));
    await act(async () => void (await readVersion(a.client).catch(() => undefined)));
    await act(async () => read());
    expect(ensureNotifications).toHaveBeenCalledTimes(1);
  });

  it("renews once more when a renewal began while the phone read what it registered with", async () => {
    const a = conn("a", true);
    const registered = { deviceId: "d_a", keys: true as const };
    let read!: () => void;
    const first = new Promise<void>((done) => (read = done));
    let reads = 0;
    const kept = { ...store, getDevice: async () => (reads++ ? registered : first.then(() => registered)) };
    await render(<Probe conns={{ a }} store={kept} />);
    await waitFor(() => expect(ensureNotifications).toHaveBeenCalledTimes(1));
    await act(async () => heardFeatures(a.client, []));
    let finish!: () => void;
    jest.mocked(ensureNotifications).mockImplementationOnce(() => new Promise<void>((done) => (finish = done)));
    await act(async () => listeners.forEach((listener) => listener("active")));
    expect(ensureNotifications).toHaveBeenCalledTimes(2);
    await act(async () => read());
    expect(ensureNotifications).toHaveBeenCalledTimes(2);
    await act(async () => finish());
    expect(ensureNotifications).toHaveBeenCalledTimes(3);
  });

  it("renews for the sign-in that took over while the one before was being renewed", async () => {
    const a = conn("a", true);
    const next = conn("a", true);
    const kept = { ...store, getDevice: async () => ({ deviceId: "d_a" }) };
    let finish!: () => void;
    jest.mocked(ensureNotifications).mockImplementationOnce(() => new Promise<void>((done) => (finish = done)));
    const { rerender } = await render(<Probe conns={{ a }} store={kept} />);
    await act(async () => rerender(<Probe conns={{ a: next }} store={kept} />));
    await act(async () => heardFeatures(next.client, ["agent-keys-v3"]));
    expect(ensureNotifications).toHaveBeenCalledTimes(1);
    await act(async () => finish());
    expect(ensureNotifications).toHaveBeenCalledTimes(2);
    expect(ensureNotifications).toHaveBeenLastCalledWith(next.client, expect.anything());
  });

  it("renews for whoever signed in while the one before was being renewed, once", async () => {
    const a = conn("a", true);
    const next = conn("a", true);
    let finish!: () => void;
    jest.mocked(ensureNotifications).mockImplementationOnce(() => new Promise<void>((done) => (finish = done)));
    const { rerender } = await render(<Probe conns={{ a }} store={store} />);
    await act(async () => rerender(<Probe conns={{ a: next }} store={store} />));
    expect(ensureNotifications).toHaveBeenCalledTimes(1);
    await act(async () => finish());
    expect(ensureNotifications).toHaveBeenCalledTimes(2);
    expect(ensureNotifications).toHaveBeenLastCalledWith(next.client, expect.anything());
  });

  it("renews a source that was renamed in the queue of its stored registration", async () => {
    const { rerender } = await render(<Probe conns={{ a: conn("a", true) }} store={store} />);
    await act(async () => rerender(<Probe conns={{ a: conn("a", true) }} store={store} />));
    await waitFor(() => expect(ensureNotifications).toHaveBeenCalledTimes(2));
    const queues = jest.mocked(ensureNotifications).mock.calls.map(([, devices]) => devices.queue);
    expect(queues.map((queue) => queue === devicesOf(store, "a").queue)).toEqual([true, true]);
  });

  it("starts no renewal after one that ends when the app's sources are gone", async () => {
    const a = conn("a", true);
    const kept = { ...store, getDevice: async () => ({ deviceId: "d_a", keys: true as const }) };
    let finish!: () => void;
    jest.mocked(ensureNotifications).mockImplementationOnce(() => new Promise<void>((done) => (finish = done)));
    const { unmount } = await render(<Probe conns={{ a }} store={kept} />);
    await act(async () => heardFeatures(a.client, []));
    await unmount();
    await act(async () => finish());
    expect(ensureNotifications).toHaveBeenCalledTimes(1);
  });

  it("renews again only when a source says something else about keys than this phone registered with", async () => {
    const saved: Record<string, unknown> = { a: { deviceId: "d_a" }, b: { deviceId: "d_b", keys: true }, c: null };
    const kept = { ...store, getDevice: jest.fn(async (id: string) => saved[id]) } as unknown as SourceStore;
    const conns = { a: conn("a", true), b: conn("b", true), c: conn("c", true) };
    const { unmount } = await render(<Probe conns={conns} store={kept} />);
    const renewed = async (id: keyof typeof conns, features?: string[]) => {
      jest.mocked(ensureNotifications).mockClear();
      await act(async () => heardFeatures(conns[id].client, features));
      return jest.mocked(ensureNotifications).mock.calls.map(([client]) => client);
    };
    expect(await renewed("a", ["share"])).toEqual([]);
    expect(await renewed("a", ["agent-keys-v3"])).toEqual([conns.a.client]);
    expect(await renewed("b", ["agent-keys-v3"])).toEqual([]);
    expect(await renewed("b", [])).toEqual([conns.b.client]);
    // This phone gets no notifications from it.
    expect(await renewed("c", ["agent-keys-v3"])).toEqual([]);
    await unmount();
    expect(await renewed("a", ["agent-keys-v3"])).toEqual([]);
  });
});
