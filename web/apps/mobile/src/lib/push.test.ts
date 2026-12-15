import { describe, expect, it } from "vitest";
import { choosePushRoute, deviceToken } from "./push";

describe("choosePushRoute", () => {
  it.each([
    [["relay", "fcm", "expo"], "android", true, "relay"],
    [["relay"], "ios", false, "relay"],
    [["fcm", "expo"], "android", true, "fcm"],
    [["fcm"], "ios", false, null],
    [["expo"], "android", true, "expo"],
    [["expo"], "android", false, null],
    [["webpush"], "android", true, null],
  ] as const)("providers %j on %s (Expo project: %s) → %s", (providers, os, expo, want) => {
    expect(choosePushRoute(providers, os, expo).route).toBe(want);
  });

  it("says why when there is no route", () => {
    const r = choosePushRoute(["webpush"], "ios", false);
    expect(r.route === null && r.reason).toMatch(/push relay/);
  });
});

describe("deviceToken", () => {
  it("tells the relay which push service to use", () => {
    expect(deviceToken("relay", "ios", "abc", "dev.cadenza.app")).toEqual({ platform: "apns", token: "abc", app: "dev.cadenza.app" });
    expect(deviceToken("relay", "android", "abc", "dev.cadenza.app")).toEqual({ platform: "fcm", token: "abc", app: "dev.cadenza.app" });
  });
  it("sends a plain token to the server's own Firebase or Expo", () => {
    expect(deviceToken("fcm", "android", "abc", "x")).toBe("abc");
    expect(deviceToken("expo", "android", "ExponentPushToken[x]", "x")).toBe("ExponentPushToken[x]");
  });
});
