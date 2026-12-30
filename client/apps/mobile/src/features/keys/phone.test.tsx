import { beforeEach, expect, it, jest } from "@jest/globals";
import { thisPhone } from "./phone";

const mockParts: Record<string, unknown> = {};
jest.mock("expo", () => ({
  requireOptionalNativeModule: (name: string) => {
    if (mockParts[name] instanceof Error) throw mockParts[name];
    return mockParts[name] ?? null;
  },
}));

beforeEach(() => {
  for (const name of Object.keys(mockParts)) delete mockParts[name];
});

const lock = (answer: () => Promise<unknown>) => (mockParts.ExpoLocalAuthentication = { authenticateAsync: jest.fn(answer) });

it("a build without the two parts says so, and nothing is thrown", async () => {
  expect(await thisPhone.unlock("Give a key")).toBe("unavailable");
  expect(await thisPhone.hideScreen()).toBeUndefined();
  mockParts.ExpoLocalAuthentication = new Error("Cannot find native module");
  mockParts.ExpoScreenCapture = new Error("Cannot find native module");
  expect(await thisPhone.unlock("Give a key")).toBe("unavailable");
  expect(await thisPhone.hideScreen()).toBeUndefined();
});

it.each<[string, () => Promise<unknown>, string]>([
  ["a yes", async () => ({ success: true }), "unlocked"],
  ["Cancel", async () => ({ success: false, error: "user_cancel" }), "cancelled"],
  ["too many tries", async () => ({ success: false, error: "lockout" }), "cancelled"],
  ["a phone without a lock on Android", async () => ({ success: false, error: "not_enrolled" }), "unavailable"],
  ["a phone without a passcode on iOS", async () => ({ success: false, error: "passcode_not_set" }), "unavailable"],
  ["a part that fails", () => Promise.reject(new Error("no activity")), "cancelled"],
])("where the phone can ask for its unlock: %s", async (_name, answer, says) => {
  lock(answer);
  expect(await thisPhone.unlock("Give a key")).toBe(says);
});

it("the screen stays hidden until the last card lets go, each once", async () => {
  const part = { preventScreenCapture: jest.fn(async () => undefined), allowScreenCapture: jest.fn(async () => undefined) };
  mockParts.ExpoScreenCapture = part;
  const [one, two] = [await thisPhone.hideScreen(), await thisPhone.hideScreen()];
  one?.();
  one?.();
  expect(part.allowScreenCapture).not.toHaveBeenCalled();
  two?.();
  expect(part.allowScreenCapture).toHaveBeenCalledTimes(1);
});

it("a screen that couldn't be hidden is not said to be, and doesn't keep the next one hidden", async () => {
  mockParts.ExpoScreenCapture = { preventScreenCapture: () => Promise.reject(new Error("no window")) };
  expect(await thisPhone.hideScreen()).toBeUndefined();
  const allow = jest.fn(async () => undefined);
  mockParts.ExpoScreenCapture = { preventScreenCapture: async () => undefined, allowScreenCapture: allow };
  (await thisPhone.hideScreen())?.();
  expect(allow).toHaveBeenCalledTimes(1);
});
