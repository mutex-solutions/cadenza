// Everything the Notifications page and its row in Settings know: the phone's own switch, each signed-in source with
// what is wrong there, and the settings that are one for all sources though each server keeps its own copy.
import { useCallback, useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { AppState } from "react-native";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import type { SourceConn } from "../../../app/connections";
import { useShell } from "../../../app/shell";
import { NotAllowed } from "../../../lib/notifyAsk";
import { oneQuiet, shownFor } from "../../../lib/oneForAll";
import { missingPushSetup } from "../../../lib/push";
import { DEV_APP } from "../../../native/devApp";
import { systemLimit, type SystemLimit } from "../../../native/notifications";
import { allowAll, mendOne, saveOne, turnOne, type Change, type Desk, type Failed } from "./changeSources";
import { alignQuiet, kept, readSource, zone, type NotifySourceState, type Store } from "./readSources";

const words = S.notifications;

export interface Notifications {
  /** Undefined until the phone has said what it keeps. */
  sources?: NotifySourceState[];
  /** Allow notifications: false whatever each source has. */
  allowed: boolean;
  limit: SystemLimit | null;
  /** Whether the page says that the phone's system stops them. */
  blocked: boolean;
  /** Why no source can send to this app at all. */
  unavailable: string;
  busy: boolean;
  settings?: NotificationSettings;
  allow: (on: boolean) => void;
  turn: (id: string, on: boolean) => void;
  mend: (id: string) => Promise<void>;
  change: (change: Change) => void;
  reload: () => void;
}

/** Reads what the phone keeps and what the servers say, again whenever the app comes back. */
function useReading(signedIn: SourceConn[], store: Store, failed: RefObject<Failed>, align?: boolean) {
  const [sources, setSources] = useState<NotifySourceState[]>();
  const [allowed, setAllowed] = useState(true);
  const [limit, setLimit] = useState<SystemLimit | null>(null);
  /** The newest reading wins; one that ends after a press is dropped. */
  const turn = useRef(0);
  const load = useCallback(async () => {
    const mine = ++turn.current;
    const late = () => mine !== turn.current;
    const [off, now, first] = await Promise.all([
      store.notificationsOff(),
      systemLimit().catch(() => null),
      Promise.all(signedIn.map((c) => kept(store, c))),
    ]);
    if (late()) return;
    setAllowed(!off);
    setLimit(now);
    // What the servers said before stays until they say it again.
    setSources((was) =>
      first.map((s) => {
        const before = was?.find((w) => w.id === s.id);
        return { ...before, ...s, log: before?.log ?? [] };
      }),
    );
    let read = await Promise.all(signedIn.map((c) => readSource(store, c, off, !off && !now?.blocked)));
    if (late()) return;
    if (align) read = await alignQuiet(read, signedIn);
    if (late()) return;
    setSources((was) =>
      read.map((s) => {
        const before = was?.find((w) => w.id === s.id);
        const trouble = s.trouble ?? (failed.current.has(s.id) ? ("unsaved" as const) : undefined);
        return { ...s, settings: s.settings ?? before?.settings, trouble, mended: !!before?.mended && !trouble };
      }),
    );
  }, [signedIn, store, failed, align]);
  const reload = useCallback(() => void load().catch(() => undefined), [load]);
  useEffect(() => {
    const readings = turn;
    reload();
    const sub = AppState.addEventListener("change", (st) => st === "active" && reload());
    return () => {
      readings.current++;
      sub.remove();
    };
  }, [reload]);
  /** Drops the reading under way: a press is about to change what it reads. */
  const drop = useCallback(() => void turn.current++, []);
  return { sources, setSources, allowed, setAllowed, limit, reload, drop };
}

/** The sources this phone is signed in to, in the order of the list. */
function useSignedIn(): SourceConn[] {
  const { list, conns } = useShell().sources;
  return useMemo(
    () =>
      (list ?? []).flatMap((s) => {
        const conn = conns[s.id];
        return conn?.signedIn ? [conn] : [];
      }),
    [list, conns],
  );
}

export function useNotifications(o: { align?: boolean } = {}): Notifications {
  const { store } = useShell();
  const signedIn = useSignedIn();
  const failed = useRef<Failed>(new Map());
  const { sources, setSources, allowed, setAllowed, limit, reload, drop } = useReading(signedIn, store, failed, o.align);
  // The person pressed a switch and Android or iOS, or they themselves, said no.
  const [refused, setRefused] = useState(false);
  const [noSetup, setNoSetup] = useState(false);
  const [busy, setBusy] = useState(false);

  const patch: Desk["patch"] = (id, next) => setSources((was) => was?.map((s) => (s.id === id ? { ...s, ...next } : s)));
  /** Runs one press; a refusal by the system or a build without push says so, whatever else fails is the source's. */
  const press = async (work: (at: Desk) => Promise<void>) => {
    drop();
    setBusy(true);
    try {
      await work({ store, failed: failed.current, patch });
    } catch (e) {
      if (missingPushSetup(e)) setNoSetup(true);
      else if (e instanceof NotAllowed) setRefused(true);
    } finally {
      setBusy(false);
      reload();
    }
  };
  const connOf = (id: string) => signedIn.find((c) => c.source.id === id);

  const settings = useMemo(() => {
    const [first, ...rest] = (sources ?? []).flatMap((s) => (s.settings ? [s.settings] : []));
    return first && { ...shownFor([first, ...rest]), quiet: oneQuiet([first.quiet, ...rest.map((s) => s.quiet)], zone()) };
  }, [sources]);
  const on = !!sources?.some((s) => s.on);
  return {
    sources,
    allowed,
    limit,
    // Before anybody chose, a refusal is only said once the phone can't ask any more.
    blocked: !!limit?.blocked && !limit.untouched && ((on && allowed) || refused || !limit.canAsk),
    unavailable: DEV_APP ? words.devApp : noSetup ? words.noSetup : "",
    busy,
    settings,
    allow: (next) => {
      setAllowed(next);
      void press((at) => allowAll(at, signedIn, next, allowed));
    },
    turn: (id, next) => {
      const conn = connOf(id);
      patch(id, { on: next, mended: false });
      if (conn) void press((at) => turnOne(at, conn, next));
    },
    mend: async (id) => {
      const conn = connOf(id);
      const now = sources?.find((s) => s.id === id);
      if (conn && now) await press((at) => mendOne(at, conn, now, allowed));
    },
    change: (next) => {
      // Shown at once; a server that didn't take it says so in its row.
      setSources((was) => was?.map((s) => (s.settings ? { ...s, settings: next(s.settings) } : s)));
      void press(async (at) => void (await Promise.all(signedIn.map((c) => saveOne(at, c, next)))));
    },
    reload,
  };
}

/** The word beside Notifications in Settings and in the menu; bad when something keeps them from arriving. */
export function notificationsWord(n: Notifications): { word: string; bad?: boolean } | undefined {
  const { sources } = n;
  if (!sources) return undefined;
  if (n.unavailable) return { word: words.rowOff };
  if (n.blocked) return { word: words.rowBlocked, bad: true };
  const live = n.allowed && !n.limit?.blocked ? sources.filter((s) => s.on) : [];
  if (!live.length) return { word: words.rowOff };
  // A server out of reach for the moment still has this phone.
  const troubles = live.map((s) => s.trouble);
  if (troubles.includes("disconnected")) return { word: words.disconnected, bad: true };
  if (troubles.some((t) => t === "relay" || t === "nopush")) return { word: words.rowNotWorking, bad: true };
  const k = n.settings;
  if (k && !k.question && !k.review && !k.request && !k.publish) return { word: words.rowNoKind };
  return { word: live.length < sources.length ? words.rowOnFor(live.length, sources.length) : words.rowOn };
}
