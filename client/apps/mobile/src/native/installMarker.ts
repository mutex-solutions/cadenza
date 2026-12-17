/**
 * The "has run since install" marker (lib/freshInstall.ts). On iOS it lives
 * in user defaults (react-native's Settings), which deleting the app clears,
 * unlike the Keychain. Android clears the secure store with the app's data
 * on uninstall, so nothing can be left over: it always counts as marked.
 */
import { Platform, Settings } from "react-native";
import type { InstallMarker } from "../lib/freshInstall";

const KEY = "cadenza.installed";

export const installMarker: InstallMarker =
  Platform.OS === "ios"
    ? {
        has: async () => Settings.get(KEY) === "1",
        set: async () => Settings.set({ [KEY]: "1" }),
      }
    : {
        has: async () => true,
        set: async () => undefined,
      };
