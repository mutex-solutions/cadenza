import { Platform } from "react-native";
import Constants from "expo-constants";
import * as Device from "expo-device";
import * as Notifications from "expo-notifications";
import { relayDeviceToken, relayHandleRequest, relayNotification, type PhoneOS } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { PushConfig } from "@cadenza/app-transport/api";
import type { DeviceIds } from "../context";
import { choosePushRoute, type PushRoute } from "../lib/push";

Notifications.setNotificationHandler({
  handleNotification: async () => ({ shouldShowBanner: true, shouldShowList: true, shouldPlaySound: true, shouldSetBadge: false }),
});

const OS: PhoneOS = Platform.OS === "ios" ? "ios" : "android";

/** The EAS project id this build was made with, or "" when the self-hoster hasn't set one. */
function projectId(): string {
  const extra = Constants.expoConfig?.extra as { eas?: { projectId?: string } } | undefined;
  return extra?.eas?.projectId ?? Constants.easConfig?.projectId ?? "";
}

async function askPermission(): Promise<void> {
  if (OS === "android") {
    await Notifications.setNotificationChannelAsync("default", { name: "Cadenza", importance: Notifications.AndroidImportance.HIGH });
  }
  let perm = await Notifications.getPermissionsAsync();
  if (!perm.granted) perm = await Notifications.requestPermissionsAsync();
  if (!perm.granted) throw new Error(`Notifications are off for Cadenza. Turn them on in ${OS === "ios" ? "iOS" : "Android"} settings.`);
}

/** Asks for permission, gets this phone's push token for the route the server offers, and registers it there. */
export async function enableNotifications(client: Client, devices: DeviceIds): Promise<void> {
  const cfg = await client.call("push-config");
  const pick = choosePushRoute(cfg.providers, OS, projectId() !== "");
  if (pick.route === null) throw new Error(pick.reason);
  await askPermission();
  const native =
    pick.route === "expo"
      ? (await Notifications.getExpoPushTokenAsync({ projectId: projectId() })).data
      : String((await Notifications.getDevicePushTokenAsync()).data);
  const out = await client.call("device-register", {
    body: {
      provider: pick.route,
      token: await registeredToken(cfg, pick.route, native),
      name: Device.modelName ?? (OS === "ios" ? "iPhone" : "Android phone"),
    },
  });
  await devices.set(out.device_id);
}

/** What the server gets for this phone: its own Firebase or Expo token, or for the relay only a sealed handle. */
async function registeredToken(cfg: PushConfig, route: PushRoute, native: string): Promise<unknown> {
  if (route !== "relay") return native;
  const req = relayHandleRequest(cfg, OS, native);
  if (!req) throw new Error("This server's push relay is not set up.");
  const res = await fetch(req.url, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(req.body) });
  if (!res.ok) throw new Error(`The push relay refused this phone (${res.status}). Try again later.`);
  return relayDeviceToken(await res.json());
}

/**
 * Shows a relay push that arrived as data only (Android): a fixed sentence for
 * its kind, since the push carries no text, and the badge count.
 */
export function onRelayPush(): () => void {
  const sub = Notifications.addNotificationReceivedListener((n) => {
    const data = n.request.content.data;
    if (n.request.content.title || !data || typeof data.kind !== "string") return;
    const shown = relayNotification(data);
    void Notifications.scheduleNotificationAsync({ content: { title: shown.title, data: { ...data, url: shown.url } }, trigger: null });
    if (shown.badge !== null) void Notifications.setBadgeCountAsync(shown.badge);
  });
  return () => sub.remove();
}

/** Stops notifications to this phone from one source. */
export async function disableNotifications(client: Client, devices: DeviceIds): Promise<void> {
  const id = await devices.get();
  if (id) await client.call("device-remove", { params: { id } }).catch(() => undefined);
  await devices.clear();
}

/** Calls onData when the owner taps a notification, including the one that opened the app. Notifications only open things. */
export function onNotificationTap(onData: (data: unknown) => void): () => void {
  const last = Notifications.getLastNotificationResponse();
  if (last) onData(last.notification.request.content.data);
  const sub = Notifications.addNotificationResponseReceivedListener((r) => onData(r.notification.request.content.data));
  return () => sub.remove();
}
