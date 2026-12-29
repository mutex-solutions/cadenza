import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { Platform } from "react-native";
import * as Notifications from "expo-notifications";
import type { SourcesLibraryStore } from "@cadenza/app-state";
import type { DeviceRegistration } from "../lib/pushRegistration";
import type { SourceConn } from "./connections";
import { useAppBadge } from "./useAppBadge";

jest.mock("expo-notifications", () => ({
  dismissNotificationAsync: jest.fn(async () => undefined),
  getPresentedNotificationsAsync: jest.fn(async () => []),
  setBadgeCountAsync: jest.fn(async () => true),
}));

const REGISTERED: Record<string, DeviceRegistration> = {
  a: { deviceId: "da", route: "relay", relayServer: "srv-a" },
  b: { deviceId: "db", route: "relay", relayServer: "srv-b" },
};

type Said = { needs: number; fromKept?: boolean; reachable?: boolean };

/** A phone signed in to these servers, with what each last said, and a question of each on its screen. */
async function phone(said: Record<string, Said>, o: { ids?: string[]; registered?: typeof REGISTERED } = {}) {
  const ids = o.ids ?? ["a", "b"];
  const registered = o.registered ?? REGISTERED;
  const listeners = new Set<() => void>();
  const libs = new Map<string, object>();
  const say = (id: string, { needs, fromKept, reachable = true }: Said) =>
    libs.set(id, { source: { id }, counts: { needs_you: needs }, reachable, ...(fromKept ? { fromKept } : {}) });
  for (const [id, s] of Object.entries(said)) say(id, s);
  const library = {
    getState: () => ({ allLibs: [...libs.values()] }),
    subscribe: (f: () => void) => {
      listeners.add(f);
      return () => void listeners.delete(f);
    },
  } as unknown as SourcesLibraryStore;
  const conns = Object.fromEntries(ids.map((id) => [id, { source: { id }, signedIn: true } as unknown as SourceConn]));
  const store = { getDevice: async (id: string) => registered[id] ?? null };
  const { result } = await renderHook(() => useAppBadge(conns, library, store));
  await act(async () => undefined);
  return {
    pushed: (n: number, server?: string) => act(async () => result.current(n, server)),
    says: (id: string, s: Said) =>
      act(async () => {
        say(id, s);
        listeners.forEach((f) => f());
      }),
  };
}

const gone = () => jest.mocked(Notifications.dismissNotificationAsync).mock.calls.map(([id]) => id);
const numbers = () => jest.mocked(Notifications.setBadgeCountAsync).mock.calls.map(([n]) => n);

const os = Platform.OS;
beforeEach(() => {
  jest.clearAllMocks();
  Platform.OS = "android";
  jest.mocked(Notifications.getPresentedNotificationsAsync).mockResolvedValue(
    ["srv-a", "srv-b", undefined].map((server) => ({
      request: { identifier: server ?? "unnamed", content: { data: { kind: "question", ...(server ? { server } : {}) } } },
    })) as unknown as Notifications.Notification[],
  );
});
afterEach(() => {
  Platform.OS = os;
});

it("a push with 0 from one server leaves the other's question, and the number stays the sum", async () => {
  const p = await phone({ a: { needs: 0 }, b: { needs: 1 } });
  expect(numbers()).toEqual([1]);
  await p.pushed(0, "srv-a");
  expect(gone()).toEqual(["srv-a", "unnamed"]);
  expect(numbers()).toEqual([1, 1]);
});

it("the number a push brings counts for the server it is from, and the others as they are here", async () => {
  Platform.OS = "ios";
  const p = await phone({ a: { needs: 0 }, b: { needs: 2 } });
  await p.pushed(3, "srv-a");
  await p.pushed(0, "srv-a");
  expect(numbers()).toEqual([2, 3, 2]);
  expect(gone()).toEqual([]);
});

it("a push that names no server, and one to a phone with one server, go on for every notification", async () => {
  const two = await phone({ a: { needs: 0 }, b: { needs: 1 } });
  await two.pushed(0);
  expect(gone()).toEqual(["srv-a", "srv-b", "unnamed"]);
  jest.mocked(Notifications.dismissNotificationAsync).mockClear();
  const one = await phone({ a: { needs: 1 } }, { ids: ["a"] });
  await one.pushed(0, "srv-a");
  expect(gone()).toEqual(["srv-a", "srv-b", "unnamed"]);
});

it("a total of 0 leaves the question of a server that has not answered yet, until it has", async () => {
  const p = await phone({ a: { needs: 0 }, b: { needs: 0, fromKept: true } });
  expect(gone()).toEqual(["srv-a", "unnamed"]);
  jest.mocked(Notifications.dismissNotificationAsync).mockClear();
  await p.says("b", { needs: 0 });
  expect(gone()).toContain("srv-b");
});

it("a server whose name on the relay is not known yet may have sent a question whose server nobody knows", async () => {
  const registered = { ...REGISTERED, b: { deviceId: "db" } };
  await phone({ a: { needs: 0 }, b: { needs: 0, reachable: false } }, { registered });
  expect(gone()).toEqual(["srv-a", "unnamed"]);
});

it("another count with the same total sets the number again and takes no question off", async () => {
  Platform.OS = "ios";
  const p = await phone({ a: { needs: 0 }, b: { needs: 1 } });
  await p.says("a", { needs: 0 });
  expect(numbers()).toEqual([1, 1]);
  Platform.OS = "android";
  await p.says("b", { needs: 0 });
  jest.mocked(Notifications.dismissNotificationAsync).mockClear();
  await p.says("a", { needs: 0 });
  expect(gone()).toEqual([]);
});
