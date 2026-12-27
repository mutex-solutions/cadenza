/** What a device that gets notifications is, in the words of both apps, by how its notifications travel. */
export function deviceKind(provider: string): string {
  if (provider === "webpush") return "Browser";
  // The app gets them by the relay, by a server's own Expo or Google credentials, or by a UnifiedPush app.
  if (["relay", "expo", "fcm", "unifiedpush"].includes(provider)) return "Phone app";
  return provider;
}
