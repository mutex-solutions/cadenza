import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { appDetails, runningVersion } from "./appVersion";

const mockApp: { native: string | null; bundle: string | undefined; commit?: string } = { native: null, bundle: undefined };
const mockUpdates: { updateId?: string; isEmbeddedLaunch?: boolean } = {};
jest.mock("expo", () => ({
  requireOptionalNativeModule: () => ({
    get updateId() {
      return mockUpdates.updateId;
    },
    get isEmbeddedLaunch() {
      return mockUpdates.isEmbeddedLaunch;
    },
  }),
}));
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
      return mockApp.bundle ? { version: mockApp.bundle, extra: { commit: mockApp.commit } } : null;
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
  expect(appDetails().split("\n")[0]).toBe(shown);
});

describe("the details for a bug report", () => {
  const commit = "da5be9ef00112233445566778899aabbccddeeff";
  const updateId = "0F3C9A1E-1111-4222-8333-444455556666";
  beforeEach(() => {
    Object.assign(mockApp, { native: "0.3.7", bundle: "0.3.8", commit });
  });

  it("name the commit and the update that came over the air, as ota.yml writes its id", () => {
    Object.assign(mockUpdates, { updateId, isEmbeddedLaunch: false });
    expect(appDetails()).toBe("0.3.8, on 0.3.7 (1000032)\nCommit da5be9ef00\nUpdate 0f3c9a1e-1111-4222-8333-444455556666");
  });
  it("say that the installed build runs, although it has an id, too", () => {
    Object.assign(mockApp, { bundle: "0.3.7" });
    Object.assign(mockUpdates, { updateId, isEmbeddedLaunch: true });
    expect(appDetails()).toBe("0.3.7 (1000032)\nCommit da5be9ef00\nUpdate none, as installed");
  });
  it("leave out a commit nobody wrote down", () => {
    Object.assign(mockApp, { commit: undefined });
    Object.assign(mockUpdates, { updateId: undefined, isEmbeddedLaunch: undefined });
    expect(appDetails()).toBe("0.3.8, on 0.3.7 (1000032)\nUpdate none, as installed");
  });
});
