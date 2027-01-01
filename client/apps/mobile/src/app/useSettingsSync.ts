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
  noteNotifications,
  notificationValues,
  notificationsWait,
  onSettingsSaved,
  parseSyncChoice,
  serverHas,
  sourceEntries,
  sourceId,
  stampOwnChanges,
  syncCategory,
  syncNotifications,
  SYNC_OFF,
  type JoinMode,
  type SeenChoices,
  type Source,
  type SyncCategory,
  type SyncChoice,
  type SyncedSource,
  type Values,
} from "@cadenza/app-state";
import { knownPrefs, type LookPrefs } from "../lib/palette";
import { STORE_KEYS } from "../lib/storeKeys";
import { isSomebodyElse, peopleOf, save, type Kept } from "./syncKept";
import { syncNotes, noteValues } from "./syncNotes";
import { notePrefs, onNoteChoice } from "../native/notePrefs";
import { secureStore } from "../native/secureStore";
import type { Appearance } from "../theme";
import type { SourceConn } from "./connections";
import type { Sources } from "./useSources";

/** The name of this kind of client beside each value it syncs. */
const BY = "phone";

/** The phone's appearance as synced values (the web uses the same names). */
function appearanceValues(appearance: Appearance, look: LookPrefs): Values {
  return { appearance, style: look.style, scheme: look.scheme, font: look.font, textSize: look.textSize };
}

type Proposal = SyncChoice & { empty?: boolean };

export interface SettingsSync {
  choice: SyncChoice;
  last: number;
  /** What the open question is about. empty: the source holds no settings of the account there yet. */
  proposal?: Proposal;
  /** The id of the source where sync went off by itself, until the switch is used again. */
  stoppedAt?: string;
  cancel(): void;
  setChoice(c: SyncChoice): void;
  syncNow(): Promise<void>;
  /**
   * Turns sync on through a source; true when it must first ask whose settings to use (then call join), "empty" when it
   * must ask although that source holds none: the account there isn't the one of last time.
   */
  turnOn(through: string, categories: SyncCategory[]): Promise<boolean | "empty">;
  /** Answers the first-time question and starts syncing. */
  join(mode: JoinMode): Promise<void>;
}

interface Deps {
  owed?(id: string): Promise<boolean>;
  appearance: Appearance;
  setAppearance(a: Appearance): void;
  look: LookPrefs;
  setLook(l: Partial<LookPrefs>): void;
  sources: Sources;
  /** What was written before the app closed is back: before that nobody can tell whether a source may go. */
  ready: boolean;
}

export function useSettingsSync(d: Deps): SettingsSync {
  const [last, setLast] = useState(0);
  const deps = useRef(d);
  deps.current = d;
  const [stoppedAt, setStoppedAt] = useState<string>();
  const { kept, key, bySync } = useKeptStamps(d, setStoppedAt);
  const { choice, setChoice, active } = useSyncChoice(kept, setStoppedAt);

  const conn = useCallback(
    (through: string) => Object.values(deps.current.sources.conns).find((c) => c.source.url === through && c.signedIn),
    [],
  );

  useThroughMoves(choice, setChoice, d.sources.list);

  const syncNow = useCallback(async () => {
    const c = conn(choice.through);
    if (!deps.current.ready || !choice.on || !choice.joined || !c) return;
    const { owner_id: account, server_id } = await c.client.call("me");
    const current = () => active.current === choice && conn(choice.through) === c;
    if (!current()) return;
    const was = kept.current;
    // A choice of an older version names no server, and an older server doesn't say its id.
    const server = server_id || was.server;
    if ((was.account && was.account !== account) || (was.server && was.server !== server)) {
      // Someone else signed in to the source, or another server is there: what the last person chose must not reach their account.
      const { id } = c.source;
      setChoice(SYNC_OFF);
      kept.current = { stoppedAt: id, people: { ...was.people, [id]: { account: was.account, server: was.server } } };
      setStoppedAt(id);
      return void (await save(kept.current));
    }
    kept.current = { ...was, account, server, people: { ...was.people, [c.source.id]: { account, server } } };
    if (was.server !== server) await save(kept.current);
    if (!(await syncRound(c, choice.categories, deps.current, bySync, { kept, current })) || !current()) return;
    await save(kept.current);
    setLast(Date.now());
  }, [choice, conn, kept, bySync, setChoice, active]);

  const through = conn(choice.through)?.client;
  // A choice about notifications goes on at once, with the time it was made at.
  useEffect(() => {
    if (!through) return;
    return onSettingsSaved(through, (saved, byThis, fields) => {
      if (byThis) return;
      const { stamps, seen } = noteNotifications(seenPrefs(kept.current), saved, Date.now(), fields);
      kept.current = { ...kept.current, notifications: stamps, seen };
      void save(kept.current);
      if (choice.categories.includes("notifications")) void syncNow().catch(() => undefined);
    });
  }, [through, choice, kept, syncNow]);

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

  const { turnOn, join, proposal, cancel } = useFirstTime({ active, setChoice, conn, kept, deps });

  return useMemo(
    () => ({ choice, last, stoppedAt, setChoice, syncNow, turnOn, join, proposal, cancel }),
    [choice, last, stoppedAt, setChoice, syncNow, turnOn, join, proposal, cancel],
  );
}

function useSyncChoice(kept: { current: Kept }, showStopped: (id: string | undefined) => void) {
  const [choice, setChoiceState] = useState<SyncChoice>(SYNC_OFF);
  const active = useRef<SyncChoice | null>(SYNC_OFF);
  useEffect(() => {
    active.current = SYNC_OFF;
    void secureStore.getItemAsync(STORE_KEYS.settingsSync).then(
      (v) => {
        if (active.current !== SYNC_OFF) return;
        active.current = parseSyncChoice(v);
        setChoiceState(active.current);
      },
      () => undefined,
    );
    return () => {
      active.current = null;
    };
  }, []);
  const setChoice = useCallback(
    (c: SyncChoice, joining = false) => {
      const { joins } = kept.current;
      if (joins && !joining) {
        // An answer is about the source and the category it was given for.
        const stays = c.on && c.through === active.current?.through;
        const left = Object.entries(joins).filter(([category]) => stays && c.categories.includes(category as SyncCategory));
        kept.current = { ...kept.current, joins: left.length ? Object.fromEntries(left) : undefined };
        void save(kept.current);
      }
      if (kept.current.stoppedAt) {
        kept.current = { ...kept.current, stoppedAt: undefined };
        void save(kept.current);
        showStopped(undefined);
      }
      active.current = c;
      setChoiceState(c);
      void secureStore.setItemAsync(STORE_KEYS.settingsSync, JSON.stringify(c)).catch(() => undefined);
    },
    [kept, showStopped],
  );
  return { choice, setChoice, active };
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
function useKeptStamps(d: Deps, showStopped: (id: string | undefined) => void) {
  const kept = useRef<Kept>({});
  const [bySync] = useState<BySync>(() => ({ appearance: {}, sources: {} }));
  const before = useRef<{ appearance: Values; list: Source[] } | null>(null);
  useEffect(() => {
    void secureStore.getItemAsync(STORE_KEYS.settingsSyncStamps).then(
      (v) => {
        try {
          // Before every category had an answer, there was one for the appearance.
          const { appearanceJoin, ...loaded } = v ? (JSON.parse(v) as Kept & { appearanceJoin?: JoinMode }) : {};
          if (appearanceJoin) loaded.joins = { appearance: appearanceJoin, ...loaded.joins };
          // Sources listed before this loaded were stamped 0; what was kept wins.
          kept.current = { ...kept.current, ...loaded, sources: { ...kept.current.sources, ...loaded.sources } };
          showStopped(loaded.stoppedAt);
        } catch {
          // unreadable: start over
        }
      },
      () => undefined,
    );
  }, [showStopped]);

  useEffect(
    () =>
      onNoteChoice((field, value) => {
        const k = kept.current;
        const notes = { ...k.notes, [field]: Math.max(Date.now(), (k.notes?.[field] ?? 0) + 1) };
        kept.current = { ...k, notes, notesSeen: { ...k.notesSeen, [field]: value } };
        void save(kept.current);
      }),
    [],
  );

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
  active: { current: SyncChoice | null };
  setChoice(c: SyncChoice, joining: boolean): void;
  conn(through: string): SourceConn | undefined;
  kept: { current: Kept };
  deps: { current: Deps };
}) {
  const { conn, setChoice, kept, deps, active } = p;
  // The proposal lives only until the page closes. The last confirmed choice keeps syncing.
  const pending = useRef<{ before: SyncChoice; next: SyncChoice; c: SourceConn }>(undefined);
  const [proposal, show] = useState<Proposal>();
  const cancel = useCallback(() => {
    pending.current = undefined;
    show(undefined);
  }, []);
  const lastTime = useCallback((before: SyncChoice) => peopleOf(kept.current, deps.current.sources.list, before.through), [kept, deps]);
  const join = useCallback(
    async (mode?: JoinMode) => {
      const request = pending.current;
      if (!request) return;
      const { next: ch, c, before } = request;
      const current = () => pending.current === request && active.current === before && conn(ch.through) === c;
      if (!current()) return;
      const now = Date.now();
      const was = kept.current;
      const joins: Kept["joins"] = {};
      const { owner_id: account, server_id: server } = await c.client.call("me");
      const next: Kept = { ...was, account, server, joins, people: { ...lastTime(before), [c.source.id]: { account, server } } };
      for (const [category, local] of await localValues(c, ch.categories, deps.current, next)) {
        const remote = await fetchSynced(c.client, category);
        if (!current()) return;
        // Sources are always combined, whatever the answer: nothing listed here is removed by joining.
        if (category !== "sources" && mode) joins[category] = mode;
        next[category] = joinStamps(category === "sources" ? "mine" : (mode ?? "theirs"), local, remote, next[category] ?? {}, now);
        if (category === "notifications") next.seen = local;
        if (category === "notes") {
          next.notesSeen = local;
          // Written down before its stamp, which alone would be read as a choice of the old default.
          if (next.notes?.notes_start) await notePrefs.setStart(await notePrefs.start(), true);
        }
      }
      // What was changed here while the source was read stays the newest.
      for (const category of ["appearance", "notifications", "notes", "sources"] as const) {
        const noted = kept.current[category];
        if (noted && next[category]) next[category] = newerStamps(was[category] ?? {}, noted, next[category]);
      }
      if (!current()) return;
      kept.current = next;
      cancel();
      setChoice({ ...ch, on: true, joined: true }, true);
      await save(kept.current);
    },
    [conn, setChoice, kept, deps, active, cancel, lastTime],
  );

  const turnOn = useCallback(
    async (through: string, categories: SyncCategory[]) => {
      const before = active.current,
        c = conn(through);
      if (!before || !c) return false;
      const next = { ...before, on: true, through, categories, joined: false };
      const request = { before, next, c };
      pending.current = request;
      const current = () => pending.current === request && active.current === before && conn(through) === c;
      const other = isSomebodyElse(lastTime(before)[c.source.id], await c.client.call("me"));
      const first = other || !before.joined || before.through !== through;
      const whose = await holdsOthers(c, first, await localValues(c, categories, deps.current, kept.current), current);
      if (whose === undefined) return false;
      if (whose || other) {
        show(whose ? next : { ...next, empty: true });
        return whose || "empty";
      }
      await join();
      return false;
    },
    [conn, join, kept, deps, active, lastTime],
  );
  return { turnOn, join, proposal, cancel };
}

/** Whether the source holds settings to ask about before these join; undefined when nobody wants to know any more. */
async function holdsOthers(
  c: SourceConn,
  first: boolean,
  here: [SyncCategory, Values][],
  current: () => boolean,
): Promise<boolean | undefined> {
  for (const [category, local] of here) {
    if (category === "sources") continue;
    const remote = await fetchSynced(c.client, category);
    if (!current()) return undefined;
    if (asksWhose(first, local, remote)) return true;
  }
  return current() ? false : undefined;
}

const syncsNotes = async (c: SourceConn, categories: SyncCategory[]) =>
  categories.includes("notes") && (await serverHas(c.client, "notes"));

const seenPrefs = (k: Kept): SeenChoices => ({ stamps: k.notifications ?? {}, seen: k.seen });

/** This phone's values for each chosen category. */
async function localValues(c: SourceConn, categories: SyncCategory[], d: Deps, k: Kept): Promise<[SyncCategory, Values][]> {
  const out: [SyncCategory, Values][] = [];
  if (categories.includes("appearance")) out.push(["appearance", appearanceValues(d.appearance, d.look)]);
  if (categories.includes("notifications")) out.push(["notifications", notificationValues(await c.client.call("notification-settings"))]);
  if (await syncsNotes(c, categories)) out.push(["notes", await noteValues()]);
  if (categories.includes("sources")) out.push(["sources", sourceEntries(d.sources.list ?? [], k.sources ?? {})]);
  return out;
}

/** What is kept, and whether the round is still wanted. */
interface Round {
  kept: { current: Kept };
  current(): boolean;
}

/**
 * Syncs each chosen category through the chosen source, applies what's newer there and keeps the stamps of each as soon
 * as it is done. False when nobody wants the round any more.
 */
async function syncRound(c: SourceConn, categories: SyncCategory[], d: Deps, bySync: BySync, { kept, current }: Round): Promise<boolean> {
  const has = await syncsNotes(c, categories);
  let waiting = false;
  for (const category of ["appearance", "notifications", "notes", "sources"] as const) {
    if (!categories.includes(category) || (category === "notes" && !has)) continue;
    if (!current()) return false;
    if (category === "notifications" && ((await d.owed?.(c.source.id)) || notificationsWait(c.client))) {
      waiting = true;
      continue;
    }
    const k = kept.current;
    const join = k.joins?.[category];
    // A round that ran beside this one may have brought the first answer already.
    const wanted = () => (current() && kept.current.joins?.[category] === join ? kept.current : undefined);
    const done = await SYNC[category](c, k, wanted, d, bySync);
    if (!done || !wanted()) return false;
    const joins = { ...kept.current.joins };
    delete joins[category];
    kept.current = { ...kept.current, ...done, joins: Object.keys(joins).length ? joins : undefined };
    void save(kept.current);
  }
  return !waiting;
}

/** Syncs one category, and returns what to keep of it; undefined when nobody wants the round any more. */
type SyncOne = (c: SourceConn, k: Kept, wanted: () => Kept | undefined, d: Deps, bySync: BySync) => Promise<Partial<Kept> | undefined>;

const SYNC: Record<SyncCategory, SyncOne> = {
  async appearance(c, k, wanted, d, bySync) {
    const r = await syncCategory(c.client, "appearance", {
      local: appearanceValues(d.appearance, d.look),
      stamps: k.appearance ?? {},
      by: BY,
      join: k.joins?.appearance,
      latest: () => wanted() && (wanted()?.appearance ?? {}),
    });
    if (!r) return undefined;
    bySync.appearance = { ...r.apply };
    const { appearance } = r.apply;
    const look = knownPrefs(r.apply);
    if (appearance === "auto" || appearance === "light" || appearance === "dark") d.setAppearance(appearance);
    if (Object.keys(look).length) d.setLook(look);
    return { appearance: r.stamps };
  },
  async notifications(c, k, wanted) {
    const kept = () => {
      const now = wanted();
      return now && seenPrefs(now);
    };
    const r = await syncNotifications(c.client, kept, { by: BY, join: k.joins?.notifications });
    return r && { notifications: r.stamps, seen: r.seen };
  },
  notes: syncNotes,
  async sources(c, k, wanted, d, bySync) {
    const sent = k.sources ?? {};
    const list = d.sources.listNow();
    const r = await syncCategory(c.client, "sources", {
      local: sourceEntries(list, sent),
      stamps: sent,
      by: BY,
      join: undefined,
      // What changes here meanwhile is compared below, once the list is as the source has it.
      latest: () => wanted() && sent,
    });
    if (!r) return undefined;
    const apply = r.apply as Record<string, SyncedSource>;
    bySync.sources = Object.fromEntries(
      Object.entries(apply).map(([id, v]) => [id, isRemoved(v) ? { removed: true } : { url: v.url, name: v.name }]),
    );
    await applySources(d.sources, list, apply);
    const stamps = { ...r.stamps };
    // Signed in to while the removal was on its way: the person's choice is the newer one.
    for (const s of d.sources.listNow()) {
      if (!s.removedElsewhere && isRemoved(apply[s.id])) stamps[s.id] = (r.stamps[s.id] ?? 0) + 1;
    }
    return { sources: newerStamps(sent, wanted()?.sources ?? {}, stamps) };
  },
};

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
