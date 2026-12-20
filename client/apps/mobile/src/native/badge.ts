import * as Notifications from "expo-notifications";

/** Sets the app icon's badge; a phone that refuses keeps its old one. */
export function setAppBadge(n: number): void {
  void Notifications.setBadgeCountAsync(n).catch(() => undefined);
}
