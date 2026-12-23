import * as Notifications from "expo-notifications";

/** Sets the app icon's badge; a phone that refuses keeps its old one. */
export function setAppBadge(n: number): void {
  void Notifications.setBadgeCountAsync(n).catch(() => undefined);
}

/** Takes every Cadenza notification off the screen, and the badge: the library counts again what needs you. */
export function clearNotifications(): void {
  void Notifications.dismissAllNotificationsAsync().catch(() => undefined);
  setAppBadge(0);
}
