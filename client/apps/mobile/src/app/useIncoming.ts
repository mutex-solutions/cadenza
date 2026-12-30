import { useEffect, useRef } from "react";
import * as Linking from "expo-linking";
import { sharedAction } from "../features/upload/shared";
import type { PendingFile } from "../features/upload/uploads";
import { notificationTarget, type NotificationTarget } from "../lib/nav";
import { onNotificationTap, onRelayPush } from "../native/notifications";
import { sharedFiles } from "../native/sharedFiles";
import { useSharedIn } from "../native/sharedIn";

/** What arrives from outside the app. */
export interface IncomingHandlers {
  /** A link that opened the app (App Link, Universal Link, cadenza://) or was shared into it. */
  onLink: (text: string) => void;
  /** Files shared into Cadenza from another app. */
  onFiles: (files: PendingFile[]) => void;
  /** Something was shared into Cadenza that it couldn't read or use: say so rather than drop it. */
  onShareProblem: (message: string) => void;
  /** A tapped notification; notifications only ever open things. */
  onNotification: (t: NotificationTarget) => void;
  /** The badge count a push brought while the app was open, and the relay's id of its server when it says one. */
  onBadge: (n: number, server: string | undefined) => void;
}

/** When each kind of arrival can be handled. */
export interface IncomingReady {
  /** The app has loaded: links (public pages, shared copies, a server to connect) open even with no source yet. */
  links: boolean;
  /** At least one source exists: shared files and notification taps need one, so they wait until then. */
  sources: boolean;
}

const SHARE_UNREADABLE = "Couldn't read what was shared. Try sharing it again, or add it with + → Upload files.";
const SHARE_UNUSABLE = "Nothing to add here. Cadenza can add files and links.";

/** A link to the development app (cadenza-dev://) reads like the same cadenza:// link. */
const plainLink = (url: string) => url.replace(/^cadenza-dev:/i, "cadenza:");

/** useIncoming routes links, Share → Cadenza and notification taps, each once the app is ready for it. */
export function useIncoming(ready: IncomingReady, h: IncomingHandlers): void {
  const handlers = useRef(h);
  handlers.current = h;
  const readyRef = useRef(ready.links);
  readyRef.current = ready.links;
  const lastUrl = useRef<string | null>(null);
  const url = Linking.useLinkingURL();
  const { shared, failed, reset } = useSharedIn();
  const { links, sources } = ready;

  useEffect(() => {
    if (!links || !url) return;
    lastUrl.current = url;
    // Expo keeps the link that opened the app while the app runs, and would give it again to the next screen that asks.
    Linking.clearInitialURL();
    handlers.current.onLink(plainLink(url));
  }, [links, url]);

  useEffect(() => {
    if (typeof Linking.addEventListener !== "function") return;
    // The hook state doesn't change when the same link opens the app again;
    // the native event still does, so deliver repeats too.
    const sub = Linking.addEventListener("url", (event) => {
      if (!readyRef.current || event.url !== lastUrl.current) return;
      handlers.current.onLink(plainLink(event.url));
    });
    return () => sub.remove();
  }, []);

  // Also while it waits for the first source.
  useEffect(() => {
    if (shared) void sharedFiles.arrived();
  }, [shared]);

  useEffect(() => {
    if (!links || !shared) return;
    const a = sharedAction(shared);
    // Files keep until there is a source to upload them to.
    if (a.kind === "files" && !sources) return;
    if (a.kind === "link") handlers.current.onLink(a.text);
    if (a.kind === "files") handlers.current.onFiles(a.files);
    if (a.kind === "none") handlers.current.onShareProblem(SHARE_UNUSABLE);
    reset();
  }, [links, sources, shared, reset]);

  useEffect(() => {
    if (!links || !failed) return;
    handlers.current.onShareProblem(SHARE_UNREADABLE);
    reset();
  }, [links, failed, reset]);

  useEffect(() => onRelayPush((n, server) => handlers.current.onBadge(n, server)), []);

  useEffect(() => {
    if (!sources) return;
    return onNotificationTap((data) => {
      const t = notificationTarget(data);
      if (t) handlers.current.onNotification(t);
    });
  }, [sources]);
}
