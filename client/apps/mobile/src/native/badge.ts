import { Platform } from "react-native";
import {
  dismissAllNotificationsAsync,
  dismissNotificationAsync,
  getPresentedNotificationsAsync,
  setBadgeCountAsync,
} from "expo-notifications";

/** The kinds that ask for something: over once nothing needs you. */
const ASKS: readonly unknown[] = ["question", "request"];

async function dismissAsked(): Promise<void> {
  const asked = (await getPresentedNotificationsAsync()).filter((n) => ASKS.includes(n.request.content.data?.kind));
  await Promise.all(asked.map((n) => dismissNotificationAsync(n.request.identifier)));
}

/**
 * Sets the app icon's badge; a phone that refuses keeps its old one. For a badge of 0 Expo takes every notification off an
 * Android screen, also news nobody has read: there only those go that are known to ask for something.
 */
export function setAppBadge(n: number): void {
  const done = n === 0 && Platform.OS === "android" ? dismissAsked() : setBadgeCountAsync(n);
  void done.catch(() => undefined);
}

/** Takes every Cadenza notification off the screen, and the badge: the library counts again what needs you. */
export function clearNotifications(): void {
  void dismissAllNotificationsAsync().catch(() => undefined);
  setAppBadge(0);
}
