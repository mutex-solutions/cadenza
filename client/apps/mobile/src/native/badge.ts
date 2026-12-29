import { Platform } from "react-native";
import {
  dismissAllNotificationsAsync,
  dismissNotificationAsync,
  getPresentedNotificationsAsync,
  setBadgeCountAsync,
  type Notification,
} from "expo-notifications";

/** The kinds that ask for something: over once nothing needs you. */
const ASKS: readonly unknown[] = ["question", "request"];

/** Picks notifications by the relay's id of their server; undefined when they don't say it. */
type OfServer = (server: string | undefined) => boolean;

const every: OfServer = () => true;

function serverOf(n: Notification): string | undefined {
  const server = n.request.content.data?.server;
  return typeof server === "string" && server ? server : undefined;
}

async function dismiss(goes: (n: Notification) => boolean): Promise<void> {
  const shown = (await getPresentedNotificationsAsync()).filter(goes);
  await Promise.all(shown.map((n) => dismissNotificationAsync(n.request.identifier)));
}

/** Takes off an Android screen what these servers asked: nothing needs you there any more. */
export function dismissAsked(of: OfServer): void {
  if (Platform.OS !== "android") return;
  void dismiss((n) => ASKS.includes(n.request.content.data?.kind) && of(serverOf(n))).catch(() => undefined);
}

/**
 * Sets the app icon's badge; a phone that refuses keeps its old one. For a badge of 0 Expo takes every notification off an
 * Android screen, also news nobody has read: there only those go that are known to ask for something, of the servers over
 * names.
 */
export function setAppBadge(n: number, over: OfServer = every): void {
  if (n === 0 && Platform.OS === "android") return dismissAsked(over);
  void setBadgeCountAsync(n).catch(() => undefined);
}

/**
 * Takes Cadenza's notifications off the screen. With stays, those of the servers it names are left there and the badge
 * waits for the next count; without it all go, and the badge.
 */
export function clearNotifications(stays?: OfServer): void {
  const all = () => dismissAllNotificationsAsync().catch(() => undefined);
  if (stays) return void dismiss((n) => !stays(serverOf(n))).catch(all);
  void all();
  setAppBadge(0);
}
