import { useEffect, useRef } from "react";
import * as Linking from "expo-linking";
import { useShareIntent } from "expo-share-intent";
import { sharedAction } from "../features/upload/shared";
import type { PendingFile } from "../features/upload/uploads";
import { notificationTarget, type NotificationTarget } from "../lib/nav";
import { onNotificationTap, onRelayPush } from "../native/notifications";

/** What arrives from outside the app. */
export interface IncomingHandlers {
  /** A link that opened the app (App Link, Universal Link, cadenza://) or was shared into it. */
  onLink: (text: string) => void;
  /** Files shared into Cadenza from another app. */
  onFiles: (files: PendingFile[]) => void;
  /** A tapped notification; notifications only ever open things (ADR-0016). */
  onNotification: (t: NotificationTarget) => void;
}

/** useIncoming routes links, Share → Cadenza and notification taps, once the app is ready for them. */
export function useIncoming(ready: boolean, h: IncomingHandlers): void {
  const handlers = useRef(h);
  handlers.current = h;
  const readyRef = useRef(ready);
  readyRef.current = ready;
  const lastUrl = useRef<string | null>(null);
  const url = Linking.useLinkingURL();
  const { hasShareIntent, shareIntent, resetShareIntent } = useShareIntent();

  useEffect(() => {
    if (!ready || !url) return;
    lastUrl.current = url;
    handlers.current.onLink(url);
  }, [ready, url]);

  useEffect(() => {
    if (typeof Linking.addEventListener !== "function") return;
    // The hook state doesn't change when the same link opens the app again;
    // the native event still does, so deliver repeats too.
    const sub = Linking.addEventListener("url", (event) => {
      if (!readyRef.current || event.url !== lastUrl.current) return;
      handlers.current.onLink(event.url);
    });
    return () => sub.remove();
  }, []);

  useEffect(() => {
    if (!ready || !hasShareIntent) return;
    const a = sharedAction(shareIntent);
    if (a.kind === "link") handlers.current.onLink(a.text);
    if (a.kind === "files") handlers.current.onFiles(a.files);
    resetShareIntent();
  }, [ready, hasShareIntent, shareIntent, resetShareIntent]);

  useEffect(onRelayPush, []);

  useEffect(() => {
    if (!ready) return;
    return onNotificationTap((data) => {
      const t = notificationTarget(data);
      if (t) handlers.current.onNotification(t);
    });
  }, [ready]);
}
