import { expect, it, vi } from "vitest";
import { STORE_KEYS, tokenKey, unsavedCanvasKey, unsentKey } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

const native = vi.hoisted(() => ({ WHEN_UNLOCKED_THIS_DEVICE_ONLY: 1, setItemAsync: vi.fn(async () => undefined), getItemAsync: vi.fn() }));
vi.mock("expo-secure-store", () => native);

it("keeps tokens and what a person wrote out of backups that another phone can restore", async () => {
  for (const key of [unsentKey("home"), unsavedCanvasKey("home")]) {
    await secureStore.setItemAsync(key, "words");
    expect(native.setItemAsync).toHaveBeenLastCalledWith(key, "words", { keychainAccessible: 1 });
  }
  await secureStore.setItemAsync(tokenKey("home"), "t");
  expect(native.setItemAsync).toHaveBeenLastCalledWith(tokenKey("home"), "t", { keychainAccessible: 1 });
  await secureStore.setItemAsync(STORE_KEYS.look, "light");
  expect(native.setItemAsync).toHaveBeenLastCalledWith(STORE_KEYS.look, "light", {});
});

it("says that the phone's secure storage failed, not how the system puts it", async () => {
  const raw = new Error("Calling the 'getValueWithKeyAsync' function has failed\n→ Caused by: A required entitlement is not present.");
  native.getItemAsync.mockRejectedValue(raw);
  await expect(secureStore.getItemAsync("k")).rejects.toMatchObject({
    message: "Couldn't use this phone's secure storage. Restart Cadenza and try again.",
    cause: raw,
  });
});
