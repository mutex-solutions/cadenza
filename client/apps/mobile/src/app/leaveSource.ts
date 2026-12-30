// How a source leaves this phone: removed here, or on another device.
import { sourceWords, markRemovedElsewhere, removeSource, type RecentStore, type Source } from "@cadenza/app-state";
import { oweSignOut, unreached } from "../lib/owedSignOuts";
import type { SourceStore, SourceToken } from "../lib/sourceStore";
import type { SourceConn } from "./connections";

export interface SourceHooks {
  recent?: RecentStore;
  /** Hears of each source that is no longer on this phone; with its name when another device removed it. */
  removed?: (id: string, elsewhere?: string) => void;
  /** Whether something written for the source was not sent, or may be. */
  waits?: (id: string) => Promise<boolean>;
  /** Hears the name and id of a source that another device removed and that stays because of it. */
  kept?: (name: string, id: string) => void;
}

export function removals(o: {
  savedSources: {
    listNow: { readonly current: Source[] };
    change: (next: (now: Source[]) => Source[]) => Promise<void>;
    /** Signs out on this phone. Rejects when the phone could not delete what goes with it. */
    leave: (id: string, ended: boolean) => Promise<void>;
  };
  on: SourceHooks;
  endSignIn: (id: string) => Promise<void>;
  forgetKept: (id: string) => Promise<void>;
  /** The sources a sign-in is on its way to. */
  arriving: ReadonlySet<string>;
}) {
  const { on, endSignIn, forgetKept, arriving } = o;
  const { listNow, change, leave } = o.savedSources;

  /** Signs out of a source nothing waits for. False when something does, also when it came only meanwhile. */
  const emptied = async ({ id }: Source, unchanged: () => boolean): Promise<boolean> => {
    const waits = async () => arriving.has(id) || !!(await on.waits?.(id));
    if (await waits()) return false;
    await endSignIn(id);
    // The server may take long to answer, and the person may have written something or signed in meanwhile.
    const words = await waits();
    if (arriving.has(id) || !unchanged()) return false;
    const gone = await leave(id, words).then(
      () => true,
      () => false,
    );
    await forgetKept(id);
    return gone && !(await waits());
  };

  return {
    async remove(id: string): Promise<void> {
      await endSignIn(id);
      await leave(id, false);
      await forgetKept(id);
      await change((now) => removeSource(now, id));
      on.removed?.(id);
    },
    async removedElsewhere(was: Source): Promise<void> {
      const { id } = was;
      const unchanged = () => listNow.current.includes(was);
      if (!unchanged()) return;
      const name = sourceWords(listNow.current, was);
      if (await emptied(was, unchanged)) {
        let gone = false;
        await change((now) => {
          gone = now.includes(was) && !arriving.has(id);
          return gone ? removeSource(now, id) : now;
        });
        if (gone) return on.removed?.(id, name);
      }
      if (was.removedElsewhere || !unchanged()) return;
      // Marked also during a sign-in: that takes it back at its end, and one that fails leaves it to the next sync.
      await change((now) => (now.includes(was) ? markRemovedElsewhere(now, id, true) : now));
      const marked = listNow.current.some((s) => s.id === id && s.removedElsewhere);
      if (marked && !arriving.has(id)) on.kept?.(name, id);
    },
  };
}

/** Signs out on the server too, so the app's sign-in and its push stop there. Out of reach, the sign-out is owed. */
export async function endOnServer(
  store: SourceStore,
  conn: SourceConn | undefined,
  tokenNow: () => SourceToken | undefined,
): Promise<void> {
  try {
    await conn?.client.call("logout");
  } catch (e) {
    const token = tokenNow();
    if (token && conn && unreached(e)) await oweSignOut(store, conn.source.url, token, Date.now()).catch(() => undefined);
  }
}
