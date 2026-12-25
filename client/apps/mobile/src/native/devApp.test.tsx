import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { Platform } from "react-native";
import type { Client } from "@cadenza/app-transport";
import type { DeviceRegistrations } from "../lib/pushRegistration";
import { signInInBrowser } from "./browserSignIn";
import { enableNotifications, pushProblem } from "./notifications";

const mockApp = { dev: false };
jest.mock("./devApp", () => ({
  get DEV_APP() {
    return mockApp.dev;
  },
}));

const mockOpen = jest.fn(async (_url: string, _redirect: string) => ({ type: "cancel" }));
jest.mock("expo-web-browser", () => ({ openAuthSessionAsync: (url: string, redirect: string) => mockOpen(url, redirect) }));
jest.mock("expo-crypto", () => ({
  getRandomBytes: (n: number) => new Uint8Array(n),
  digest: async () => new ArrayBuffer(32),
  CryptoDigestAlgorithm: { SHA256: "SHA-256" },
}));
jest.mock("expo-notifications", () => ({ setNotificationHandler: jest.fn() }));
jest.mock("expo-application", () => ({ applicationId: "solutions.mutex.cadenza.dev" }));

afterEach(() => {
  mockOpen.mockClear();
  mockApp.dev = false;
  jest.restoreAllMocks();
});

describe("the development app", () => {
  it("knows itself by its app id", () => {
    expect(jest.requireActual<{ DEV_APP: boolean }>("./devApp").DEV_APP).toBe(true);
  });

  it.each([
    [false, "android", "cadenza://signin"],
    [false, "ios", "cadenza://signin"],
    [true, "android", "cadenza-dev://signin"],
    [true, "ios", "cadenza://signin"],
  ] as const)("development app %s on %s comes back from the browser at %s", async (dev, os, redirect) => {
    mockApp.dev = dev;
    jest.replaceProperty(Platform, "OS", os);
    expect(await signInInBrowser("https://h.io")).toBeNull();
    const [url, back] = mockOpen.mock.calls[0] ?? ["", ""];
    expect(back).toBe(redirect);
    expect(new URL(url).searchParams.get("app_redirect")?.split("?")[0]).toBe(redirect);
  });

  it("says it gets no notifications, without asking the server or the phone", async () => {
    mockApp.dev = true;
    const call = jest.fn();
    const client = { call } as unknown as Client;
    expect(await pushProblem(client)).toMatch(/Cadenza Dev gets no notifications/);
    await expect(enableNotifications(client, {} as DeviceRegistrations)).rejects.toThrow(/Cadenza Dev gets no notifications/);
    expect(call).not.toHaveBeenCalled();
  });
});
