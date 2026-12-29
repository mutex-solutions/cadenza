import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { Platform } from "react-native";
import * as Notifications from "expo-notifications";
import type { Client } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { NotAllowed } from "../lib/notifyAsk";
import { memDeviceIds } from "../test/shellSources";
import { fakeClient } from "../test/source";
import { setAppBadge } from "./badge";
import { canNotify, enableNotifications, onNotificationTap, onRelayPush, onTestArrived, systemLimit, testsShown } from "./notifications";

type Received = { request: { content: { title?: string | null; data?: Record<string, string> } } };

jest.mock("expo-notifications", () => ({
  PermissionStatus: { UNDETERMINED: "undetermined" },
  AndroidImportance: { NONE: 2, MIN: 3, LOW: 4, DEFAULT: 5, HIGH: 6 },
  getPermissionsAsync: jest.fn(async () => ({ granted: true })),
  requestPermissionsAsync: jest.fn(async () => ({ granted: true })),
  setNotificationChannelAsync: jest.fn(async () => null),
  getNotificationChannelAsync: jest.fn(async () => null),
  setNotificationHandler: jest.fn(),
  addNotificationReceivedListener: jest.fn(),
  getPresentedNotificationsAsync: jest.fn(async () => []),
  scheduleNotificationAsync: jest.fn(async () => "n1"),
  setBadgeCountAsync: jest.fn(async () => true),
  getLastNotificationResponse: jest.fn(() => null),
  clearLastNotificationResponse: jest.fn(),
  addNotificationResponseReceivedListener: jest.fn(() => ({ remove: jest.fn() })),
}));

/** The tests run as iOS unless they say Android; the name in the sentence is read once. */
const BLOCKED = { blocked: true, why: "Blocked by iOS" };

describe("what the phone's own settings let through", () => {
  const channel = (importance: number) =>
    jest
      .mocked(Notifications.getNotificationChannelAsync)
      .mockResolvedValue({ importance } as Awaited<ReturnType<typeof Notifications.getNotificationChannelAsync>>);
  const os = Platform.OS;

  beforeEach(() => {
    Platform.OS = "android";
  });
  afterEach(() => {
    Platform.OS = os;
    jest.mocked(Notifications.getNotificationChannelAsync).mockResolvedValue(null);
  });

  it("is everything, unless the permission or Android's own switch for them is off, or they are silent", async () => {
    expect(await systemLimit()).toBeNull();
    channel(6);
    expect(await systemLimit()).toBeNull();
    channel(4);
    expect(await systemLimit()).toEqual({ blocked: false, why: S.notifications.phoneSilences });
    channel(2);
    expect(await systemLimit()).toEqual(BLOCKED);
    channel(6);
    jest
      .mocked(Notifications.getPermissionsAsync)
      .mockResolvedValueOnce({ granted: false } as Awaited<ReturnType<typeof Notifications.getPermissionsAsync>>);
    expect(await systemLimit()).toEqual(BLOCKED);
  });

  it("tells a permission nobody was asked for from a refused one, and one that can be asked for again from one that can't", async () => {
    const says = (status: string, canAskAgain: boolean) =>
      jest
        .mocked(Notifications.getPermissionsAsync)
        .mockResolvedValueOnce({ granted: false, status, canAskAgain } as Awaited<ReturnType<typeof Notifications.getPermissionsAsync>>);
    says("undetermined", true);
    expect(await systemLimit()).toEqual({ blocked: true, why: "", canAsk: true, untouched: true });
    says("denied", true);
    expect(await systemLimit()).toEqual({ ...BLOCKED, canAsk: true });
    says("denied", false);
    expect(await systemLimit()).toEqual(BLOCKED);
  });

  it("stops turning on with the reason when Android's own switch for them is off", async () => {
    channel(2);
    const { client, call } = fakeClient({ "push-config": { providers: ["relay"] } });
    await expect(enableNotifications(client, memDeviceIds())).rejects.toThrow(new NotAllowed(BLOCKED.why));
    expect(call).not.toHaveBeenCalledWith("device-register", expect.anything());
  });
});

describe("relay push display", () => {
  let received: ((n: Received) => void) | undefined;

  beforeEach(() => {
    jest.mocked(Notifications.scheduleNotificationAsync).mockClear();
    jest.mocked(Notifications.setBadgeCountAsync).mockClear();
    received = undefined;
    jest.mocked(Notifications.addNotificationReceivedListener).mockImplementation((fn) => {
      received = fn as unknown as (n: Received) => void;
      return { remove: jest.fn() } as ReturnType<typeof Notifications.addNotificationReceivedListener>;
    });
  });

  it("shows a data-only relay push with the fixed wording for its kind and the badge count", () => {
    const stop = onRelayPush((n) => setAppBadge(n));
    received?.({
      request: { content: { title: null, data: { kind: "question", id: "t_1", badge: "2", server: "srv" } } },
    });
    expect(Notifications.scheduleNotificationAsync).toHaveBeenCalledWith({
      content: {
        title: "An agent asks a question",
        body: "Open Cadenza to see it.",
        data: { kind: "question", id: "t_1", badge: "2", server: "srv", url: "/a/t_1" },
      },
      trigger: null,
    });
    expect(Notifications.setBadgeCountAsync).toHaveBeenCalledWith(2);
    stop();
  });

  it("leaves the other notifications on an Android screen when a data-only relay push says nothing needs you", () => {
    const os = Platform.OS;
    Platform.OS = "android";
    const stop = onRelayPush((n) => setAppBadge(n));
    received?.({ request: { content: { title: null, data: { kind: "shared", id: "t_1", badge: "0", server: "srv" } } } });
    stop();
    Platform.OS = os;
    expect(Notifications.scheduleNotificationAsync).toHaveBeenCalledTimes(1);
    // Expo takes every notification off the screen for a badge of 0.
    expect(Notifications.setBadgeCountAsync).not.toHaveBeenCalled();
  });

  it("says which server a badge count is from, when the push names one", () => {
    const counted = jest.fn();
    const stop = onRelayPush(counted);
    received?.({ request: { content: { data: { kind: "shared", id: "t_1", badge: "0", server: "srv" } } } });
    received?.({ request: { content: { data: { kind: "shared", id: "t_1", badge: "3" } } } });
    stop();
    expect(counted.mock.calls).toEqual([
      [0, "srv"],
      [3, undefined],
    ]);
  });

  it("does not announce a key request without a source offering keys", () => {
    const stop = onRelayPush((n) => setAppBadge(n));
    received?.({ request: { content: { data: { kind: "key", id: "kr_1", badge: "1", server: "srv" } } } });
    stop();
    expect(Notifications.scheduleNotificationAsync).not.toHaveBeenCalled();
    expect(Notifications.setBadgeCountAsync).not.toHaveBeenCalled();
  });

  it("leaves a push that already carries the fixed title to the system", () => {
    const stop = onRelayPush((n) => setAppBadge(n));
    received?.({
      request: {
        content: {
          title: "An agent asks a question",
          data: { kind: "question", id: "t_1", badge: "2", server: "srv" },
        },
      },
    });
    expect(Notifications.scheduleNotificationAsync).not.toHaveBeenCalled();
    stop();
  });
});

describe("a test that reached this phone", () => {
  const RELAY = { title: "Cadenza", data: { kind: "test", server: "srv" } };
  const OWN = { title: "Cadenza", body: "Test notification from your server", data: { url: "/" } };
  const QUESTION = { title: "An agent asks a question", data: { kind: "question", server: "srv" } };

  it("is told from every other notification, with its server when it names one", () => {
    let received: ((n: Received) => void) | undefined;
    jest.mocked(Notifications.addNotificationReceivedListener).mockImplementation((fn) => {
      received = fn as unknown as (n: Received) => void;
      return { remove: jest.fn() } as ReturnType<typeof Notifications.addNotificationReceivedListener>;
    });
    const heard = jest.fn();
    onTestArrived(heard);
    for (const content of [QUESTION, RELAY, OWN]) received?.({ request: { content } });
    expect(heard.mock.calls).toEqual([["srv"], [undefined]]);
  });

  it("is found among those that came while the app was away, in milliseconds on both systems", async () => {
    const at = Date.UTC(2026, 11, 28);
    const shown = [
      { date: at / 1000, request: { content: RELAY } },
      { date: at, request: { content: OWN } },
      { date: at, request: { content: QUESTION } },
    ];
    jest.mocked(Notifications.getPresentedNotificationsAsync).mockResolvedValueOnce(shown as unknown as Notifications.Notification[]);
    expect(await testsShown()).toEqual([{ server: "srv", at }, { at }]);
  });
});

describe("notification taps", () => {
  type Response = Notifications.NotificationResponse;
  const response = (identifier: string, id: string) =>
    ({ notification: { request: { identifier, content: { data: { id } } } } }) as unknown as Response;
  let tapped: ((r: Response) => void) | undefined;
  /** The response Expo keeps until it is cleared. */
  let last: Response | null;
  let now: number;

  beforeEach(() => {
    last = null;
    now = 1_000_000;
    jest.spyOn(Date, "now").mockImplementation(() => now);
    jest.mocked(Notifications.getLastNotificationResponse).mockImplementation(() => last);
    jest.mocked(Notifications.clearLastNotificationResponse).mockImplementation(() => {
      last = null;
    });
    jest.mocked(Notifications.addNotificationResponseReceivedListener).mockImplementation((fn) => {
      tapped = fn;
      return { remove: jest.fn() } as ReturnType<typeof Notifications.addNotificationResponseReceivedListener>;
    });
  });

  afterEach(() => {
    jest.restoreAllMocks();
  });

  it("opens the notification that started the app once, however late the app subscribes again", () => {
    last = response("m1", "t_1");
    const onData = jest.fn();
    onNotificationTap(onData)();
    now += 60_000;
    // Subscribing again (the sources arrive, a source signs in) opens nothing new.
    const stop = onNotificationTap(onData);
    expect(onData).toHaveBeenCalledTimes(1);
    expect(onData).toHaveBeenCalledWith({ id: "t_1" });
    tapped?.(response("m2", "t_2"));
    expect(onData).toHaveBeenLastCalledWith({ id: "t_2" });
    stop();
  });

  it("opens a tap made while the app listened once, not again for the next subscriber", () => {
    const onData = jest.fn();
    const stop = onNotificationTap(onData);
    last = response("m3", "t_3");
    tapped?.(last);
    stop();
    now += 60_000;
    onNotificationTap(onData)();
    expect(onData).toHaveBeenCalledTimes(1);
  });

  it("opens a tap once when it is handed over twice, as the activity and Expo both may after a stop", () => {
    const onData = jest.fn();
    const stop = onNotificationTap(onData);
    tapped?.(response("m7", "t_7"));
    tapped?.(response("m7", "t_7"));
    expect(onData).toHaveBeenCalledTimes(1);
    expect(onData).toHaveBeenCalledWith({ id: "t_7" });
    stop();
  });

  it("opens the same notification again when it is tapped again", () => {
    const onData = jest.fn();
    const stop = onNotificationTap(onData);
    tapped?.(response("m8", "t_8"));
    now += 5_000;
    tapped?.(response("m8", "t_8"));
    expect(onData).toHaveBeenCalledTimes(2);
    stop();
  });
});

describe("the phone's permission", () => {
  const server = (providers: string[]): Client => fakeClient({ "push-config": { providers } }).client;

  it("is never asked for by looking, only by turning notifications on", async () => {
    jest
      .mocked(Notifications.getPermissionsAsync)
      .mockResolvedValue({ granted: false } as Awaited<ReturnType<typeof Notifications.getPermissionsAsync>>);
    expect(await systemLimit()).toEqual(BLOCKED);
    expect(await canNotify(server(["relay"]))).toBe(true);
    expect(await canNotify(server(["webpush"]))).toBe(false);
    expect(Notifications.requestPermissionsAsync).not.toHaveBeenCalled();
    const on = enableNotifications(server(["relay"]), memDeviceIds());
    await expect(on).rejects.toBeInstanceOf(NotAllowed);
    expect(Notifications.requestPermissionsAsync).toHaveBeenCalledTimes(1);
  });

  it("isn't worth a question while the server can't be asked", async () => {
    expect(await canNotify(fakeClient({ "push-config": new Error("offline") }).client)).toBe(false);
  });
});
