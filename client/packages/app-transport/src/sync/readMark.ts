/** An optimistic read mark and the changes to undo if the server refuses it. */
import type { SyncState } from "./types.ts";

export function readMark({ inbox, threads }: SyncState, id: string) {
  const row = inbox.find((t) => t.id === id);
  const view = threads[id];
  const read = row?.unread ? { ...row, unread: false } : row;
  const marked = view?.thread.unread ? { ...view, thread: { ...view.thread, unread: false } } : view;
  return {
    patch: {
      inbox: inbox.map((t) => (t === row && read ? read : t)),
      threads: marked ? { ...threads, [id]: marked } : threads,
    },
    // Put back only what this call changed, never a newer answer or a removed thread.
    undo({ inbox, threads }: SyncState) {
      return {
        inbox: inbox.map((t) => (t === read && row ? row : t)),
        threads: view && threads[id] === marked ? { ...threads, [id]: view } : threads,
      };
    },
  };
}
