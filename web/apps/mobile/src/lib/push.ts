/**
 * How this phone gets notifications from one source (ADR-0016):
 * - "relay": the official app on any server. The server sends only "this
 *   device, this kind, this id" to the push relay, which wakes the phone
 *   through Google (FCM) or Apple (APNs); the phone then fetches the content
 *   from the server itself. The token is the phone's native push token.
 * - "fcm": a self-hoster's own Firebase project, Android only, native token.
 * - "expo": a self-hoster's own Expo project (v0.1), Expo push token.
 */
export type PushRoute = "relay" | "fcm" | "expo";

export type PhoneOS = "android" | "ios";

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
    reason:
      os === "ios"
        ? "This server can't send to iPhones yet: it needs the push relay (see docs/self-hosting.md)."
        : "This server can't send to phones yet: turn on the push relay or Firebase on the server (see docs/self-hosting.md).",
  };
}

/** The token sent with device-register for a route: relay tokens name the platform so the relay picks FCM or APNs. */
export function deviceToken(route: PushRoute, os: PhoneOS, native: string, appId: string): unknown {
  if (route === "relay") return { platform: os === "ios" ? "apns" : "fcm", token: native, app: appId };
  return native;
}
