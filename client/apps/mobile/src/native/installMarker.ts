/**
 * The "has run since install" marker (lib/freshInstall.ts). On iOS it lives
 * in user defaults (react-native's Settings), which deleting the app clears,
 * unlike the Keychain. Android clears the secure store with the app's data
 * on uninstall, so nothing can be left over: it always counts as marked.
 */
import { Platform, Settings } from "react-native";
import type { InstallMarker } from "../lib/freshInstall";

const KEY = "cadenza.installed";

/** Whether this install has run before, known at once: nothing asynchronous answers while the app's code still loads. */
export const ranBefore = (): boolean => Platform.OS !== "ios" || Settings.get(KEY) === "1";

export const installMarker: InstallMarker = {
  has: async () => ranBefore(),
  set: async () => {
    if (Platform.OS === "ios") Settings.set({ [KEY]: "1" });
  },
};
