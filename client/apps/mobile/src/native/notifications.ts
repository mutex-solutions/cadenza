import { Linking, Platform } from "react-native";
import Constants from "expo-constants";
import * as Device from "expo-device";
import {
  AndroidImportance,
  PermissionStatus,
  type NotificationResponse,
  addNotificationReceivedListener,
  addNotificationResponseReceivedListener,
  clearLastNotificationResponse,
  getDevicePushTokenAsync,
  getExpoPushTokenAsync,
  getLastNotificationResponse,
  getNotificationChannelAsync,
  getPermissionsAsync,
  getPresentedNotificationsAsync,
  requestPermissionsAsync,
  scheduleNotificationAsync,
  setNotificationChannelAsync,
  setNotificationHandler,
} from "expo-notifications";
import { relayNotification, type PhoneOS } from "@cadenza/app-state";
import { PlainError, type Client } from "@cadenza/app-transport";
import { NotAllowed } from "../lib/notifyAsk";
import { arrivedTest } from "../lib/notifyTest";
import {
  canSendToPhone,
  disablePushRegistration,
  enablePushNotifications,
  ensurePushRegistration,
  phonePushProblem,
  type DeviceRegistrations,
  type PushProblem,
  type PushRegistrationDeps,
} from "../lib/pushRegistration";
import type { PushRoute } from "../lib/push";
import { S } from "@cadenza/strings";
import { DEV_APP } from "./devApp";
import { PHONE_SYSTEM } from "./phoneSystem";

setNotificationHandler({
  handleNotification: async () => ({ shouldShowBanner: true, shouldShowList: true, shouldPlaySound: true, shouldSetBadge: false }),
});

const OS: PhoneOS = Platform.OS === "ios" ? "ios" : "android";

/** The EAS project id this build was made with, or "" when the self-hoster hasn't set one. */
function projectId(): string {
  const extra = Constants.expoConfig?.extra as { eas?: { projectId?: string } } | undefined;
  return extra?.eas?.projectId ?? Constants.easConfig?.projectId ?? "";
}

function nativeDeviceName(): string {
  return Device.modelName ?? (OS === "ios" ? "iPhone" : "Android phone");
}

/** The one Android channel: people can turn it off or make it silent, and no app can undo that. */
const CHANNEL = "default";

/** What the phone's own settings do to notifications that arrive: hold them all back, or show them without a sound. */
export interface SystemLimit {
  blocked: boolean;
  why: string;
  /** Android or iOS would ask the person now. Without it only the phone's settings help. */
  canAsk?: boolean;
  /** Nobody was ever asked: nothing was refused either. */
  untouched?: boolean;
}

const BLOCKED: SystemLimit = { blocked: true, why: S.notifications.blocked(PHONE_SYSTEM) };

/**
 * What the phone's own settings do to notifications, or null when they arrive and ring. The one place that knows whether
 * they are blocked, by the app's permission or by Android's channel. Never asks the person.
 */
export async function systemLimit(): Promise<SystemLimit | null> {
  const { granted, status, canAskAgain } = await getPermissionsAsync();
  if (!granted) {
    if (status === PermissionStatus.UNDETERMINED) return { blocked: true, why: "", canAsk: true, untouched: true };
    return canAskAgain ? { ...BLOCKED, canAsk: true } : BLOCKED;
  }
  const channel = Platform.OS === "android" ? await getNotificationChannelAsync(CHANNEL) : null;
  if (channel?.importance === AndroidImportance.NONE) return BLOCKED;
  const silent = channel?.importance === AndroidImportance.MIN || channel?.importance === AndroidImportance.LOW;
  return silent ? { blocked: false, why: S.notifications.phoneSilences } : null;
}

/** Asks the system for permission where it hasn't been given; fails as NotAllowed when notifications stay blocked. */
export async function askPermission(): Promise<void> {
  if (OS === "android") {
    await setNotificationChannelAsync(CHANNEL, { name: "Cadenza", importance: AndroidImportance.HIGH });
  }
  if (!(await hasPermission())) await requestPermissionsAsync();
  const limit = await systemLimit();
  if (limit?.blocked) throw new NotAllowed(limit.why);
}

/** Opens the app's page in the phone's own settings. */
export const openPhoneSettings = (): Promise<void> => Linking.openSettings();

async function hasPermission(): Promise<boolean> {
  return (await getPermissionsAsync()).granted;
}

async function nativeToken(route: PushRoute): Promise<string> {
  if (route === "expo") return (await getExpoPushTokenAsync({ projectId: projectId() })).data;
  return String((await getDevicePushTokenAsync()).data);
}

function deps(client: Client, devices: DeviceRegistrations): PushRegistrationDeps {
  return {
    client,
    devices,
    now: Date.now,
    os: OS,
    hasExpoProject: projectId() !== "",
    deviceName: nativeDeviceName(),
    fetch: (input, init) => globalThis.fetch(input, init),
    askPermission,
    hasPermission,
    nativeToken,
  };
}

/** Asks for permission, gets this phone's push token for the route the server offers, and registers it there. */
export async function enableNotifications(client: Client, devices: DeviceRegistrations): Promise<void> {
  if (DEV_APP) throw new PlainError(S.notifications.devApp);
  await enablePushNotifications(deps(client, devices));
}

/** Why this phone can't be registered for notifications from this source, or null when it can. */
export function pushProblem(client: Client): Promise<PushProblem | null> {
  // The page says it for the whole app.
  if (DEV_APP) return Promise.resolve(null);
  return phonePushProblem({ client, os: OS, hasExpoProject: projectId() !== "", fetch: (input, init) => globalThis.fetch(input, init) });
}

/** Whether this phone could get notifications from this source; also false when the source can't be asked now. */
export function canNotify(client: Client): Promise<boolean> {
  if (DEV_APP) return Promise.resolve(false);
  return canSendToPhone({ client, os: OS, hasExpoProject: projectId() !== "" });
}

/** Keeps this source's registration good without prompting (ensurePushRegistration). */
export async function ensureNotifications(client: Client, devices: DeviceRegistrations): Promise<void> {
  await ensurePushRegistration(deps(client, devices));
}

/**
 * Shows a relay push that arrived as data only (foreground fallback): what
 * the relay would show, the server's title and body, or with "No names"
 * fixed wording for its kind. onBadge gets its badge count, with the relay's id of its server. A request for a key says nothing here: no source has confirmed it.
 */
export function onRelayPush(onBadge: (n: number, server: string | undefined) => void): () => void {
  const sub = addNotificationReceivedListener((n) => {
    const data = n.request.content.data;
    if (n.request.content.title || !data || typeof data.kind !== "string" || data.kind === "key") return;
    const shown = relayNotification(data);
    void scheduleNotificationAsync({
      content: { title: shown.title, body: shown.body, data: { ...data, url: shown.url } },
      trigger: null,
    });
    if (shown.badge !== null) onBadge(shown.badge, typeof data.server === "string" && data.server ? data.server : undefined);
  });
  return () => sub.remove();
}

/**
 * Calls onTest when a test really reaches this phone while the app is open, with the relay's id of its server when it
 * came through the relay. Nothing the server says about sending counts.
 */
export function onTestArrived(onTest: (server: string | undefined) => void): () => void {
  const sub = addNotificationReceivedListener((n) => {
    const test = arrivedTest(n.request.content);
    if (test) onTest(test.server);
  });
  return () => sub.remove();
}

/** The tests that reached this phone while the app was away and still stand among its notifications. */
export async function testsShown(): Promise<{ server?: string; at: number }[]> {
  return (await getPresentedNotificationsAsync()).flatMap((n) => {
    const test = arrivedTest(n.request.content);
    // iOS says seconds, Android milliseconds.
    return test ? [{ ...test, at: n.date < 1e11 ? n.date * 1000 : n.date }] : [];
  });
}

/** Stops notifications to this phone from one source; a failed removal keeps the registration for a retry. */
export async function disableNotifications(client: Client, devices: DeviceRegistrations): Promise<void> {
  await disablePushRegistration({ client, devices });
}

/** How soon the same tap can be handed over a second time (by the activity and Expo, or as an event and the last response). */
const SAME_TAP_MS = 2000;

/** The tap handled last and when: handed over twice it opens once, tapped again later it opens again. */
let handled: { id: string; at: number } | undefined;

/** Calls onData when the owner taps a notification, including the one that opened the app. Notifications only open things. */
export function onNotificationTap(onData: (data: unknown) => void): () => void {
  const handle = (r: NotificationResponse) => {
    // Expo keeps the last response until it is cleared, and would give it again to the next subscriber.
    clearLastNotificationResponse();
    const id = r.notification.request.identifier;
    const at = Date.now();
    if (id && id === handled?.id && at - handled.at < SAME_TAP_MS) return;
    handled = { id, at };
    onData(r.notification.request.content.data);
  };
  const last = getLastNotificationResponse();
  if (last) handle(last);
  const sub = addNotificationResponseReceivedListener(handle);
  return () => sub.remove();
}
