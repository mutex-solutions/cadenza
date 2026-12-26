import { expect, it, vi } from "vitest";
import { STORE_KEYS, tokenKey, unsavedCanvasKey, unsentKey } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

const native = vi.hoisted(() => ({ WHEN_UNLOCKED_THIS_DEVICE_ONLY: 1, setItemAsync: vi.fn(async () => undefined) }));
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
