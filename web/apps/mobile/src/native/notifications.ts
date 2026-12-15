import { Platform } from "react-native";
import Constants from "expo-constants";
import * as Device from "expo-device";
import * as Notifications from "expo-notifications";
import type { Client } from "@cadenza/app-transport";
import type { DeviceIds } from "../context";
import { choosePushRoute, deviceToken, type PhoneOS } from "../lib/push";

Notifications.setNotificationHandler({
  handleNotification: async () => ({ shouldShowBanner: true, shouldShowList: true, shouldPlaySound: true, shouldSetBadge: false }),
});

const OS: PhoneOS = Platform.OS === "ios" ? "ios" : "android";
const APP_ID = "dev.cadenza.app";

/** The EAS project id this build was made with, or "" when the self-hoster hasn't set one. */
export function projectId(): string {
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
  const { providers } = await client.call("push-config");
  const pick = choosePushRoute(providers, OS, projectId() !== "");
  if (pick.route === null) throw new Error(pick.reason);
  await askPermission();
  const native =
    pick.route === "expo"
      ? (await Notifications.getExpoPushTokenAsync({ projectId: projectId() })).data
      : String((await Notifications.getDevicePushTokenAsync()).data);
  const out = await client.call("device-register", {
    body: {
      provider: pick.route,
      token: deviceToken(pick.route, OS, native, APP_ID),
      name: Device.modelName ?? (OS === "ios" ? "iPhone" : "Android phone"),
    },
  });
  await devices.set(out.device_id);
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
