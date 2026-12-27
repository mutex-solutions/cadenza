import { dismissAllNotificationsAsync, setBadgeCountAsync } from "expo-notifications";

/** Sets the app icon's badge; a phone that refuses keeps its old one. */
export function setAppBadge(n: number): void {
  void setBadgeCountAsync(n).catch(() => undefined);
}

/** Takes every Cadenza notification off the screen, and the badge: the library counts again what needs you. */
export function clearNotifications(): void {
  void dismissAllNotificationsAsync().catch(() => undefined);
  setAppBadge(0);
}
