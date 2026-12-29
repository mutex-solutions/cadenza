import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act } from "@testing-library/react-native";
import { Platform } from "react-native";
import * as Notifications from "expo-notifications";
import { setAppBadge } from "./badge";

jest.mock("expo-notifications", () => ({
  dismissAllNotificationsAsync: jest.fn(async () => undefined),
  dismissNotificationAsync: jest.fn(async () => undefined),
  getPresentedNotificationsAsync: jest.fn(async () => []),
  setBadgeCountAsync: jest.fn(async () => true),
}));

const shown = (...list: { id: string; kind?: string }[]) =>
  jest
    .mocked(Notifications.getPresentedNotificationsAsync)
    .mockResolvedValue(
      list.map(({ id, kind }) => ({ request: { identifier: id, content: { data: kind ? { kind } : null } } })) as unknown as Awaited<
        ReturnType<typeof Notifications.getPresentedNotificationsAsync>
      >,
    );

describe("the app icon's badge", () => {
  const os = Platform.OS;
  beforeEach(() => {
    jest.clearAllMocks();
    shown();
  });
  afterEach(() => {
    Platform.OS = os;
  });

  it("is the number of what needs you, also none on an iPhone", () => {
    Platform.OS = "ios";
    setAppBadge(3);
    setAppBadge(0);
    expect(jest.mocked(Notifications.setBadgeCountAsync).mock.calls).toEqual([[3], [0]]);
  });

  it("leaves unread news on an Android screen when nothing needs you, and takes off what was asked", async () => {
    Platform.OS = "android";
    // Android itself shows what comes while the app is closed: such a notification doesn't say its kind.
    shown({ id: "asks", kind: "question" }, { id: "access", kind: "request" }, { id: "news", kind: "shared" }, { id: "unsaid" });
    await act(async () => setAppBadge(0));
    // Expo takes every notification off the screen for a badge of 0.
    expect(Notifications.setBadgeCountAsync).not.toHaveBeenCalled();
    expect(Notifications.dismissAllNotificationsAsync).not.toHaveBeenCalled();
    expect(jest.mocked(Notifications.dismissNotificationAsync).mock.calls).toEqual([["asks"], ["access"]]);
    setAppBadge(2);
    expect(Notifications.setBadgeCountAsync).toHaveBeenCalledWith(2);
  });
});
