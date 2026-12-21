import { describe, expect, it } from "vitest";
import { choosePushRoute, missingPushSetup } from "./push";

it("only treats a missing Firebase setup as a build problem", () => {
  expect(
    missingPushSetup(new Error("Unable to get Firebase Messaging instance. Did you configure `googleServicesFile` path in app config?")),
  ).toBe(true);
  expect(missingPushSetup(new Error("Permission denied"))).toBe(false);
  expect(missingPushSetup(new Error("Firebase Messaging token request timed out"))).toBe(false);
});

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

  it("says why when there is no route, without pointing people at developer docs", () => {
    const ios = choosePushRoute(["webpush"], "ios", false);
    expect(ios.route === null && ios.reason).toBe("This server can't send to iPhones yet. Ask its owner to turn on the push relay.");
    const android = choosePushRoute(["webpush"], "android", true);
    expect(android.route === null && android.reason).toBe(
      "This server can't send to phones yet. Ask its owner to turn on the push relay or Firebase.",
    );
  });
});
