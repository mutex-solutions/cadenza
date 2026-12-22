import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import * as Notifications from "expo-notifications";
import { onNotificationTap, onRelayPush } from "./notifications";

type Received = { request: { content: { title?: string | null; data?: Record<string, string> } } };

jest.mock("expo-notifications", () => ({
  setNotificationHandler: jest.fn(),
  addNotificationReceivedListener: jest.fn(),
  scheduleNotificationAsync: jest.fn(async () => "n1"),
  setBadgeCountAsync: jest.fn(async () => true),
  getLastNotificationResponse: jest.fn(() => null),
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

  beforeEach(() => {
    jest.mocked(Notifications.addNotificationResponseReceivedListener).mockImplementation((fn) => {
      tapped = fn;
      return { remove: jest.fn() } as ReturnType<typeof Notifications.addNotificationResponseReceivedListener>;
    });
  });

  it("opens the notification that started the app once, however often it is read again", () => {
    jest.mocked(Notifications.getLastNotificationResponse).mockReturnValue(response("m1", "t_1"));
    const onData = jest.fn();
    onNotificationTap(onData)();
    // Subscribing again (the sources arrive, a source signs in) reads the same response: it opens nothing new.
    const stop = onNotificationTap(onData);
    tapped?.(response("m1", "t_1"));
    expect(onData).toHaveBeenCalledTimes(1);
    expect(onData).toHaveBeenCalledWith({ id: "t_1" });
    tapped?.(response("m2", "t_2"));
    expect(onData).toHaveBeenLastCalledWith({ id: "t_2" });
    stop();
  });

  it("opens a tap once when it is handed over twice, as the activity and Expo both may after a stop", () => {
    jest.mocked(Notifications.getLastNotificationResponse).mockReturnValue(null);
    const onData = jest.fn();
    const stop = onNotificationTap(onData);
    tapped?.(response("m7", "t_7"));
    tapped?.(response("m7", "t_7"));
    expect(onData).toHaveBeenCalledTimes(1);
    expect(onData).toHaveBeenCalledWith({ id: "t_7" });
    stop();
  });
});
