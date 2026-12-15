import { describe, expect, it } from "vitest";
import { choosePushRoute } from "./push";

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
