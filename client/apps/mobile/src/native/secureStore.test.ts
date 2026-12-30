import { expect, it, vi } from "vitest";
import { accountKey, notifySettingsKey, STORE_KEYS, tokenKey, unsavedCanvasKey, unsentKey } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

const native = vi.hoisted(() => ({
  WHEN_UNLOCKED_THIS_DEVICE_ONLY: 1,
  setItemAsync: vi.fn(async () => undefined),
  getItemAsync: vi.fn(),
  deleteItemAsync: async () => undefined,
}));
vi.mock("expo-secure-store", () => native);
vi.mock("expo-file-system", () => ({ File: class {}, Paths: {} }));

it("keeps tokens, accounts and what a person wrote or read out of backups that another phone can restore", async () => {
  const read = [STORE_KEYS.recent, STORE_KEYS.legacyToken, accountKey("home"), notifySettingsKey("home")];
  for (const key of [unsentKey("home"), unsavedCanvasKey("home"), ...read]) {
    await secureStore.setItemAsync(key, "words");
    expect(native.setItemAsync).toHaveBeenLastCalledWith(key, "words", { keychainAccessible: 1 });
  }
  await secureStore.setItemAsync(tokenKey("home"), "t");
  expect(native.setItemAsync).toHaveBeenLastCalledWith(tokenKey("home"), "t", { keychainAccessible: 1 });
  await secureStore.setItemAsync(STORE_KEYS.look, "light");
  expect(native.setItemAsync).toHaveBeenLastCalledWith(STORE_KEYS.look, "light", {});
});

it("keeps what it remembers of computers out of those backups too", async () => {
  for (const key of [STORE_KEYS.keyPins, `${"cadenza.key-pin."}o_1.m_1`]) {
    await secureStore.setItemAsync(key, "x");
    expect(native.setItemAsync).toHaveBeenLastCalledWith(key, "x", { keychainAccessible: 1 });
  }
});

it("says that the phone's secure storage failed, not how the system puts it", async () => {
  const raw = new Error("Calling the 'getValueWithKeyAsync' function has failed\n→ Caused by: A required entitlement is not present.");
  native.getItemAsync.mockRejectedValue(raw);
  await expect(secureStore.getItemAsync("k")).rejects.toMatchObject({
    message: "Couldn't use this phone's secure storage. Restart Cadenza and try again.",
    cause: raw,
  });
});
