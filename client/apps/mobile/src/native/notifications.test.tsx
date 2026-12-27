import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import * as Notifications from "expo-notifications";
import { onNotificationTap, onRelayPush } from "./notifications";

type Received = { request: { content: { title?: string | null; data?: Record<string, string> } } };

jest.mock("expo-notifications", () => ({
  setNotificationHandler: jest.fn(),
  addNotificationReceivedListener: jest.fn(),
  scheduleNotificationAsync: jest.fn(async () => "n1"),
  setBadgeCountAsync: jest.fn(async () => true),
  getLastNotificationResponse: jest.fn(() => null),
  clearLastNotificationResponse: jest.fn(),
  addNotificationResponseReceivedListener: jest.fn(() => ({ remove: jest.fn() })),
}));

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
    const stop = onRelayPush();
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

  it("does not announce a key request without a source offering keys", () => {
    const stop = onRelayPush();
    received?.({ request: { content: { data: { kind: "key", id: "kr_1", badge: "1", server: "srv" } } } });
    stop();
    expect(Notifications.scheduleNotificationAsync).not.toHaveBeenCalled();
    expect(Notifications.setBadgeCountAsync).not.toHaveBeenCalled();
  });

  it("leaves a push that already carries the fixed title to the system", () => {
    const stop = onRelayPush();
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
