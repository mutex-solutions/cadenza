/**
 * Settings sync on the phone (like VS Code's): the appearance, notification choices and the list of sources are kept
 * on one source the person picks, the newest value of each setting winning. Each source is its own entry, and a
 * removed one stays removed on every device. Sign-ins never sync, so a source that arrives this way shows Sign in.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppState } from "react-native";
import {
  asksWhose,
  fetchSynced,
  isRemoved,
  joinStamps,
  knowSources,
  newerStamps,
  notificationValues,
  parseSyncChoice,
  serverHas,
  sourceEntries,
  sourceId,
  stampChanges,
  stampOwnChanges,
  syncCategory,
  syncNotifications,
  SYNC_OFF,
  type JoinMode,
  type Source,
  type Stamps,
  type SyncCategory,
  type SyncChoice,
  type SyncedSource,
  type Values,
} from "@cadenza/app-state";
import { knownPrefs, type LookPrefs } from "../lib/palette";
import { STORE_KEYS } from "../lib/storeKeys";
import { notePrefs } from "../native/notePrefs";
import { secureStore } from "../native/secureStore";
import type { Appearance } from "../theme";
import type { SourceConn } from "./connections";
import type { Sources } from "./useSources";

/** The phone's appearance as synced values (the web uses the same names). */
function appearanceValues(appearance: Appearance, look: LookPrefs): Values {
  return { appearance, style: look.style, scheme: look.scheme, font: look.font, textSize: look.textSize };
}

export interface SettingsSync {
  choice: SyncChoice;
  last: number;
  setChoice(c: SyncChoice): void;
  syncNow(): Promise<void>;
  /** Turns sync on through a source; true when it must first ask whose settings to use (then call join). */
  turnOn(through: string, categories: SyncCategory[]): Promise<boolean>;
  /** Answers the first-time question and starts syncing. */
  join(mode: JoinMode): Promise<void>;
}

interface Deps {
  appearance: Appearance;
  setAppearance(a: Appearance): void;
  look: LookPrefs;
  setLook(l: Partial<LookPrefs>): void;
  sources: Sources;
  /** What was written before the app closed is back: before that nobody can tell whether a source may go. */
  ready: boolean;
}

interface Kept {
  appearance?: Stamps;
  /** The explicit choice, for this account’s first appearance merge. */
  appearanceJoin?: JoinMode;
  sources?: Stamps;
  notifications?: Stamps;
  /** The notification choices the last sync saw. */
  seen?: Values;
  notes?: Stamps;
  /** The choices about notes the last sync saw. */
  notesSeen?: Values;
  /** The account these were synced with. */
  account?: string;
}

const save = (k: Kept) => secureStore.setItemAsync(STORE_KEYS.settingsSyncStamps, JSON.stringify(k)).catch(() => undefined);

export function useSettingsSync(d: Deps): SettingsSync {
  const [choice, setChoiceState] = useState<SyncChoice>(SYNC_OFF);
  const [last, setLast] = useState(0);
  const deps = useRef(d);
  deps.current = d;
  const { kept, key, bySync } = useKeptStamps(d);

  useEffect(() => {
    void secureStore.getItemAsync(STORE_KEYS.settingsSync).then(
      (v) => setChoiceState(parseSyncChoice(v)),
      () => undefined,
    );
  }, []);

  const conn = useCallback(
    (through: string) => Object.values(deps.current.sources.conns).find((c) => c.source.url === through && c.signedIn),
    [],
  );

  const setChoice = useCallback((c: SyncChoice) => {
    setChoiceState(c);
    void secureStore.setItemAsync(STORE_KEYS.settingsSync, JSON.stringify(c)).catch(() => undefined);
  }, []);

  useThroughMoves(choice, setChoice, d.sources.list);

  const syncNow = useCallback(async () => {
    const c = conn(choice.through);
    if (!deps.current.ready || !choice.on || !choice.joined || !c) return;
    const account = (await c.client.call("me")).owner_id;
    if (kept.current.account && kept.current.account !== account) {
      // Someone else signed in to the source: what the last person chose must not reach their account.
      kept.current = {};
      await save(kept.current);
      return setChoice(SYNC_OFF);
    }
    const start = { ...kept.current, account };
    // A second sync can start while this one waits for the source.
    kept.current = { ...start };
    delete kept.current.appearanceJoin;
    const out = await syncRound(c, choice.categories, deps.current, start, bySync);
    // What the person chose meanwhile is newer than what this round brought.
    const stamps = (of: "appearance" | "sources") => newerStamps(start[of] ?? {}, kept.current[of] ?? {}, out[of] ?? {});
    kept.current = { ...out, appearance: stamps("appearance"), sources: stamps("sources") };
    await save(kept.current);
    setLast(Date.now());
  }, [choice, conn, kept, bySync, setChoice]);

  // Sync when turned on, after a change here (a moment later), and when the app comes back.
  useEffect(() => {
    if (!d.ready || !choice.on || !choice.joined) return;
    const t = setTimeout(() => void syncNow().catch(() => undefined), 1500);
    return () => clearTimeout(t);
  }, [d.ready, choice.on, choice.joined, key, syncNow]);
  useEffect(() => {
    const sub = AppState.addEventListener("change", (s) => s === "active" && void syncNow().catch(() => undefined));
    return () => sub.remove();
  }, [syncNow]);

  const { turnOn, join } = useFirstTime({ choice, setChoice, conn, kept, deps });

  return useMemo(() => ({ choice, last, setChoice, syncNow, turnOn, join }), [choice, last, setChoice, syncNow, turnOn, join]);
}

/** The source settings sync through may move to another address: the choice names the source by it, and goes along. */
function useThroughMoves(choice: SyncChoice, setChoice: (c: SyncChoice) => void, list: Source[] | undefined): void {
  const urls = useRef(new Map<string, string>());
  useEffect(() => {
    const { through } = choice;
    if (!list || !through) return;
    const its = list.some((s) => s.url === through)
      ? undefined
      : (list.find((s) => urls.current.get(s.id) === through) ?? list.find((s) => s.id === sourceId(through)));
    urls.current = new Map(list.map((s) => [s.id, s.url]));
    if (its) setChoice({ ...choice, through: its.url });
  }, [choice, setChoice, list]);
}

/** What sync is setting here, by key: a change to just that is not the person's. */
interface BySync {
  appearance: Values;
  sources: Values;
}

/** Loads the stamps kept on this phone and stamps what changes here, so the newest choice wins wherever it was made. */
function useKeptStamps(d: Deps) {
  const kept = useRef<Kept>({});
  const [bySync] = useState<BySync>(() => ({ appearance: {}, sources: {} }));
  const before = useRef<{ appearance: Values; list: Source[] } | null>(null);
  useEffect(() => {
    void secureStore.getItemAsync(STORE_KEYS.settingsSyncStamps).then(
      (v) => {
        try {
          const loaded = v ? (JSON.parse(v) as Kept) : {};
          // Sources listed before this loaded were stamped 0; what was kept wins.
          kept.current = { ...kept.current, ...loaded, sources: { ...kept.current.sources, ...loaded.sources } };
        } catch {
          // unreadable: start over
        }
      },
      () => undefined,
    );
  }, []);

  const list = d.sources.list;
  const appearance = appearanceValues(d.appearance, d.look);
  const key = JSON.stringify({ appearance, list });
  useEffect(() => {
    if (list === undefined) return;
    const was = before.current;
    before.current = { appearance, list };
    const k = kept.current;
    const known = knowSources(list, k.sources ?? {});
    if (!was) {
      kept.current = { ...k, sources: known };
      return;
    }
    const now = Date.now();
    kept.current = {
      ...k,
      appearance: stampOwnChanges(was.appearance, appearance, k.appearance ?? {}, bySync.appearance, now),
      sources: stampOwnChanges(sourceEntries(was.list, known), sourceEntries(list, known), known, bySync.sources, now),
    };
    void save(kept.current);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- key is the content of appearance and list
  }, [key, list]);
  return { kept, key, bySync };
}

/** The first turn-on: asks whose settings to use when the source already holds some, and joins with the answer. */
function useFirstTime(p: {
  choice: SyncChoice;
  setChoice(c: SyncChoice): void;
  conn(through: string): SourceConn | undefined;
  kept: { current: Kept };
  deps: { current: Deps };
}) {
  const { conn, setChoice, kept, deps } = p;
  // The latest choice, for a join that follows a turn-on before React re-renders.
  const latest = useRef(p.choice);
  latest.current = p.choice;
  const join = useCallback(
    async (mode?: JoinMode) => {
      const ch = latest.current;
      const c = conn(ch.through);
      if (!c) return;
      const now = Date.now();
      const next: Kept = { ...kept.current, account: (await c.client.call("me")).owner_id };
      delete next.appearanceJoin;
      for (const [category, local] of await localValues(c, ch.categories, deps.current, next)) {
        const remote = await fetchSynced(c.client, category);
        if (category === "appearance" && mode) next.appearanceJoin = mode;
        // Sources are always combined: nothing listed here is removed by joining.
        next[category] = joinStamps(category === "sources" ? "mine" : (mode ?? "theirs"), local, remote, next[category] ?? {}, now);
        if (category === "notifications") next.seen = local;
        if (category === "notes") {
          next.notesSeen = local;
          // Written down before its stamp, which alone would be read as a choice of the old default.
          if (next.notes?.notes_start) await notePrefs.setStart(await notePrefs.start());
        }
      }
      kept.current = next;
      await save(next);
      latest.current = { ...ch, on: true, joined: true };
      setChoice(latest.current);
    },
    [conn, setChoice, kept, deps],
  );

  const turnOn = useCallback(
    async (through: string, categories: SyncCategory[]) => {
      const first = !latest.current.joined || latest.current.through !== through;
      const starting = { ...latest.current, on: true, through, categories, joined: false };
      latest.current = starting;
      setChoice(starting);
      const c = conn(through);
      if (!c) return false;
      try {
        for (const [category, local] of await localValues(c, categories, deps.current, kept.current)) {
          if (category !== "sources" && asksWhose(first, local, await fetchSynced(c.client, category))) return true;
        }
        await join();
        return false;
      } catch (e) {
        if (latest.current === starting) {
          latest.current = { ...starting, on: false };
          setChoice(latest.current);
        }
        throw e;
      }
    },
    [conn, join, setChoice, kept, deps],
  );
  return { turnOn, join };
}

const syncsNotes = async (c: SourceConn, categories: SyncCategory[]) =>
  categories.includes("notes") && (await serverHas(c.client, "notes"));

/** The choices about notes as synced values; the web uses the same names. */
const noteValues = async (): Promise<Values> => ({
  notes_start: await notePrefs.start(),
  everything_seen: await notePrefs.flag("notesNoticeSeen"),
});

/** The choices about notes change in several places, so what differs from the last sync is stamped as changed now. */
async function syncNotes(c: SourceConn, k: Kept): Promise<Pick<Kept, "notes" | "notesSeen">> {
  const here = await noteValues();
  const forgotten = await notePrefs.forgotten();
  // The person left this phone and is back: their account's choices win, and what is here now is no change to send.
  if (forgotten) k = { ...k, notes: {}, notesSeen: undefined };
  // Nobody chose how notes start: the default may be another than the last sync saw, and that is no change to send.
  const seen = k.notesSeen && ((await notePrefs.chosenStart()) ? k.notesSeen : { ...k.notesSeen, notes_start: here.notes_start });
  const own = seen ? stampChanges(seen, here, k.notes ?? {}, Date.now()) : (k.notes ?? {});
  const r = await syncCategory(c.client, "notes", here, own, "phone");
  const { notes_start: start, everything_seen: noticeSeen } = r.apply;
  if (start === "owner" || start === "level") await notePrefs.setStart(start);
  else if (forgotten || r.stamps.notes_start) await notePrefs.setStart(await notePrefs.start());
  if (typeof noticeSeen === "boolean") await notePrefs.setFlag("notesNoticeSeen", noticeSeen);
  return { notes: r.stamps, notesSeen: await noteValues() };
}

/** This phone's values for each chosen category. */
async function localValues(c: SourceConn, categories: SyncCategory[], d: Deps, k: Kept): Promise<[SyncCategory, Values][]> {
  const out: [SyncCategory, Values][] = [];
  if (categories.includes("appearance")) out.push(["appearance", appearanceValues(d.appearance, d.look)]);
  if (categories.includes("notifications")) out.push(["notifications", notificationValues(await c.client.call("notification-settings"))]);
  if (await syncsNotes(c, categories)) out.push(["notes", await noteValues()]);
  if (categories.includes("sources")) out.push(["sources", sourceEntries(d.sources.list ?? [], k.sources ?? {})]);
  return out;
}

/** syncRound syncs each chosen category through the chosen source, applies what's newer there, and returns what to keep. */
async function syncRound(c: SourceConn, categories: SyncCategory[], d: Deps, k: Kept, bySync: BySync): Promise<Kept> {
  const { appearanceJoin, ...out } = k;
  if (categories.includes("appearance")) {
    const r = await syncCategory(
      c.client,
      "appearance",
      appearanceValues(d.appearance, d.look),
      k.appearance ?? {},
      "phone",
      appearanceJoin,
    );
    bySync.appearance = { ...r.apply };
    const { appearance } = r.apply;
    const look = knownPrefs(r.apply);
    if (appearance === "auto" || appearance === "light" || appearance === "dark") d.setAppearance(appearance);
    if (Object.keys(look).length) d.setLook(look);
    out.appearance = r.stamps;
  }
  if (categories.includes("notifications")) {
    const r = await syncNotifications(c.client, { stamps: k.notifications ?? {}, seen: k.seen }, "phone", Date.now());
    out.notifications = r.stamps;
    out.seen = r.seen;
  }
  if (await syncsNotes(c, categories)) Object.assign(out, await syncNotes(c, k));
  if (categories.includes("sources")) {
    const list = d.sources.listNow();
    const r = await syncCategory(c.client, "sources", sourceEntries(list, k.sources ?? {}), k.sources ?? {}, "phone");
    const apply = r.apply as Record<string, SyncedSource>;
    bySync.sources = Object.fromEntries(
      Object.entries(apply).map(([id, v]) => [id, isRemoved(v) ? { removed: true } : { url: v.url, name: v.name }]),
    );
    await applySources(d.sources, list, apply);
    out.sources = { ...r.stamps };
    // Signed in to while the removal was on its way: the person's choice is the newer one.
    for (const s of d.sources.listNow()) {
      if (!s.removedElsewhere && isRemoved(apply[s.id])) out.sources[s.id] = (r.stamps[s.id] ?? 0) + 1;
    }
  }
  return out;
}

/**
 * Adds, renames or removes the sources another device changed; a new one arrives signed out. One that stayed here
 * after a removal is asked about again each time: it goes once nothing waits for it.
 */
async function applySources(sources: Sources, list: Source[], apply: Record<string, SyncedSource>) {
  for (const [id, v] of Object.entries(apply)) {
    const here = list.find((s) => s.id === id);
    if (isRemoved(v)) {
      if (here) await sources.removedElsewhere(here);
    } else if (!here || here.removedElsewhere) {
      if (sourceId(v.url) === id) await sources.addSignedOut(v.url, v.name);
    } else if (v.name && v.name !== here.name) {
      await sources.rename(id, v.name);
    }
  }
  for (const s of list) if (s.removedElsewhere && !(s.id in apply)) await sources.removedElsewhere(s);
}
