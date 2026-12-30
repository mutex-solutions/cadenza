// Everything the Notifications page and its row in Settings know: the phone's own switch, each signed-in source with
// what is wrong there, and the settings that are one for all sources though each server keeps its own copy.
import { sourceWords } from "@cadenza/app-state";
import { useCallback, useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { AppState } from "react-native";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import type { SourceConn } from "../../../app/connections";
import { useShell } from "../../../app/shell";
import { NotAllowed } from "../../../lib/notifyAsk";
import type { NotifyChange } from "../../../lib/keptNotify";
import { inOneZone, shownFor, varying, type OneSetting } from "../../../lib/oneForAll";
import { missingPushSetup } from "../../../lib/push";
import { DEV_APP } from "../../../native/devApp";
import { systemLimit, type SystemLimit } from "../../../native/notifications";
import { allowAll, changeAll, mendOne, turnOne, type Desk, type Failed } from "./changeSources";
import { kept, keptSettings, readSource, type NotifySourceState, type Store } from "./readSources";

const words = S.notifications;

export const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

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
  /** What the page says of the sources that notify this phone; while none does, of all, and then nothing can be changed. */
  settings?: NotificationSettings;
  /** Those settings that are not the same at all of these sources. */
  varies: ReadonlySet<OneSetting>;
  /** These sources, each with its own settings, their quiet hours in one time zone. */
  each: { id: string; name: string; settings: NotificationSettings }[];
  /** Whether any source would take a change. */
  settable: boolean;
  allow: (on: boolean) => void;
  turn: (id: string, on: boolean) => void;
  mend: (id: string) => Promise<void>;
  /** Sets it at every source that notifies this phone. onLate: somebody chose since what the page showed, and that stays. */
  change: (change: NotifyChange, onLate?: () => void) => void;
  reload: () => void;
}

/** What reached the phone while a page reading was under way: newer than what that reading found. */
function useNewer() {
  /** The servers that took what waited for them, since their settings last couldn't be read. */
  const took = useRef(new Set<string>());
  const now = useRef(new Map<string, Awaited<ReturnType<typeof keptSettings>>>());
  return useMemo(
    () => ({
      took: took.current,
      now: now.current,
      over: (read: NotifySourceState): NotifySourceState => {
        const s = { ...read, ...now.current.get(read.id) };
        const answered = !s.owed && s.trouble === "away" && took.current.has(s.id);
        return answered ? { ...s, trouble: undefined } : s;
      },
    }),
    [],
  );
}

/** Reads what the phone keeps and what the servers say, again whenever the app comes back. */
function useReading(signedIn: SourceConn[], store: Store, failed: RefObject<Failed>) {
  const [sources, setSources] = useState<NotifySourceState[]>();
  const [allowed, setAllowed] = useState(true);
  const [limit, setLimit] = useState<SystemLimit | null>(null);
  /** The newest reading wins; one that ends after a press is dropped. */
  const turn = useRef(0);
  const newer = useNewer();
  const load = useCallback(async () => {
    const mine = ++turn.current;
    const late = () => mine !== turn.current;
    newer.now.clear();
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
    const read = await Promise.all(
      signedIn.map((c) => {
        const onAway = () => void newer.took.delete(c.source.id);
        return readSource(store, c, { off, live: !off && !now?.blocked, onAway });
      }),
    );
    if (late()) return;
    setSources((was) =>
      read.map(newer.over).map((s) => {
        const before = was?.find((w) => w.id === s.id);
        const trouble = s.trouble ?? (failed.current.has(s.id) ? ("unsaved" as const) : undefined);
        return { ...s, trouble, mended: !!before?.mended && !trouble };
      }),
    );
  }, [signedIn, store, failed, newer]);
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
  // A change set here shows at once, and what waited for a server is no longer called unsaved once it is there.
  useEffect(
    () =>
      store.onNotifySettings((id, settled) => {
        if (settled) newer.took.add(id);
        const show = async () => {
          const now = await keptSettings(store, id, (await store.notifyKept(id)).record !== null);
          newer.now.set(id, now);
          setSources((was) => was?.map((s) => (s.id === id ? newer.over(s) : s)));
        };
        void show().catch(() => undefined);
      }),
    [store, newer],
  );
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

/** What each server is called on this phone, after a rename or a change of address. */
function useNamedSources(read: NotifySourceState[] | undefined) {
  const { list } = useShell().sources;
  // What isn't saved is said first: pressing Retry is what the person can do about it.
  return useMemo(
    () =>
      read?.map((s) => {
        const current = list?.find((x) => x.id === s.id);
        const name = current ? sourceWords(list, current) : s.name;
        return { ...s, name, ...(s.owed && { trouble: "unsaved" as const }) };
      }),
    [read, list],
  );
}

export function useNotifications(): Notifications {
  const { store, toast } = useShell();
  const signedIn = useSignedIn();
  const failed = useRef<Failed>(new Map());
  const { sources: read, setSources, allowed, setAllowed, limit, reload, drop } = useReading(signedIn, store, failed);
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

  const sources = useNamedSources(read);
  const on = !!sources?.some((s) => s.on);
  const shown = useMemo(() => {
    const some = (sources ?? []).filter((s) => s.on || !on).flatMap(({ id, name, settings }) => (settings ? [{ id, name, settings }] : []));
    const quiet = inOneZone(
      some.map((s) => s.settings.quiet),
      zone(),
    );
    const each = some.map((s, i) => ({ ...s, settings: { ...s.settings, quiet: quiet[i] ?? s.settings.quiet } }));
    const [first, ...rest] = each.map((s) => s.settings);
    return { each, settings: first && shownFor([first, ...rest]), varies: varying(each.map((s) => s.settings)) };
  }, [sources, on]);
  return {
    sources,
    allowed,
    limit,
    // Before anybody chose, a refusal is only said once the phone can't ask any more.
    blocked: !!limit?.blocked && !limit.untouched && ((on && allowed) || refused || !limit.canAsk),
    unavailable: DEV_APP ? words.devApp : noSetup ? words.noSetup : "",
    busy,
    ...shown,
    settable: on,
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
    change: (next, onLate) => {
      const shownAt = new Map(sources?.flatMap((s) => (s.on ? [[s.id, s.settings]] : [])));
      const those = signedIn.filter((c) => shownAt.has(c.source.id));
      const work = async (at: Desk) => {
        if (!(await changeAll(at, those, next, shownAt))) return;
        onLate?.();
        // Seen once the sheet is closed.
        toast(words.choseSince);
      };
      void press((at) => work(at).catch(() => toast(words.failed)));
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
