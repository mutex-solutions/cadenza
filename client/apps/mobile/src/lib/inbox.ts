/**
 * Whether an open thread should be marked read now: once when it
 * opens, and again whenever the server says it changed, but only while the app
 * is on screen.
 */
export function shouldMarkRead(o: { loaded: boolean; unread: boolean; active: boolean; markedThisOpen: boolean }): boolean {
  return o.loaded && o.active && (o.unread || !o.markedThisOpen);
}
