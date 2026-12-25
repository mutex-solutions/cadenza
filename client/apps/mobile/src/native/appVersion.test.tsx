import { expect, it, jest } from "@jest/globals";
import { appVersion, runningVersion } from "./appVersion";

const mockApp: { native: string | null; bundle: string | undefined } = { native: null, bundle: undefined };
jest.mock("expo-application", () => ({
  get nativeApplicationVersion() {
    return mockApp.native;
  },
  nativeBuildVersion: "1000032",
}));
jest.mock("expo-constants", () => ({
  __esModule: true,
  default: {
    get expoConfig() {
      return mockApp.bundle ? { version: mockApp.bundle } : null;
    },
  },
}));

it.each([
  ["the installed build", "0.3.3", "0.3.3", "0.3.3", "0.3.3 (1000032)"],
  ["a later release that came over the air", "0.3.3", "0.3.5", "0.3.5", "0.3.5, on 0.3.3 (1000032)"],
  ["a build that says nothing about its bundle", "0.3.3", undefined, "0.3.3", "0.3.3 (1000032)"],
  ["an earlier release put back over the air", "0.3.6", "0.3.5", "0.3.5", "0.3.5, on 0.3.6 (1000032)"],
  ["a release over the air on its candidate", "0.3.5-rc.1", "0.3.5", "0.3.5", "0.3.5, on 0.3.5-rc.1 (1000032)"],
  ["no version at all", null, undefined, null, "unknown (1000032)"],
])("tells the version of %s", (_name, native, bundle, running, shown) => {
  Object.assign(mockApp, { native, bundle });
  expect(runningVersion()).toBe(running);
  expect(appVersion()).toBe(shown);
});
