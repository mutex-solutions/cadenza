import type { PhoneOS } from "@cadenza/app-state";
import { S } from "@cadenza/strings";

/**
 * How this phone gets notifications from one source:
 * - "relay": the official app on any server. The server sends only "this
 *   device, this kind, this id" to the push relay, which wakes the phone
 *   through Google (FCM) or Apple (APNs); the phone then fetches the content
 *   from the server itself. The phone seals its native push token at the
 *   relay and registers only the handle (@cadenza/app-state relayHandleRequest).
 * - "fcm": a self-hoster's own Firebase project, Android only, native token.
 * - "expo": a self-hoster's own Expo project (v0.1), Expo push token.
 */
export type PushRoute = "relay" | "fcm" | "expo";

/** Expo cannot initialise messaging in Android builds without google-services.json. */
export function missingPushSetup(error: unknown): boolean {
  return error instanceof Error && /Unable to get Firebase Messaging instance|Default FirebaseApp is not initialized/i.test(error.message);
}

/** The route to register, from the providers the server offers (push-config), or null with the reason. */
export function choosePushRoute(
  providers: readonly string[],
  os: PhoneOS,
  hasExpoProject: boolean,
): { route: PushRoute } | { route: null; reason: string } {
  if (providers.includes("relay")) return { route: "relay" };
  if (os === "android" && providers.includes("fcm")) return { route: "fcm" };
  if (providers.includes("expo") && hasExpoProject) return { route: "expo" };
  return {
    route: null,
    reason: os === "ios" ? S.notifications.pushUnavailableIos : S.notifications.pushUnavailableAndroid,
  };
}
