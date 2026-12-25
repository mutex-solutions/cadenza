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
  notificationValues,
  parseSyncChoice,
  serverHas,
  sourceEntries,
  sourceId,
  stampChanges,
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
import type { LookPrefs } from "../lib/palette";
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
}

interface Kept {
  appearance?: Stamps;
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
  const applying = useRef(false);
  const { kept, key } = useKeptStamps(d, applying);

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

  const syncNow = useCallback(async () => {
    const c = conn(choice.through);
    if (!choice.on || !choice.joined || !c) return;
    const account = (await c.client.call("me")).owner_id;
    if (kept.current.account && kept.current.account !== account) {
      // Someone else signed in to the source: what the last person chose must not reach their account.
      kept.current = {};
      await save(kept.current);
      return setChoice(SYNC_OFF);
    }
    kept.current = { ...kept.current, account };
    applying.current = true;
    try {
      kept.current = await syncRound(c, choice.categories, deps.current, kept.current);
      await save(kept.current);
      setLast(Date.now());
    } finally {
      applying.current = false;
    }
  }, [choice, conn, kept, setChoice]);

  // Sync when turned on, after a change here (a moment later), and when the app comes back.
  useEffect(() => {
    if (!choice.on || !choice.joined) return;
    const t = setTimeout(() => void syncNow().catch(() => undefined), 1500);
    return () => clearTimeout(t);
  }, [choice.on, choice.joined, key, syncNow]);
  useEffect(() => {
    const sub = AppState.addEventListener("change", (s) => s === "active" && void syncNow().catch(() => undefined));
    return () => sub.remove();
  }, [syncNow]);

  const { turnOn, join } = useFirstTime({ choice, setChoice, conn, kept, deps });

  return useMemo(() => ({ choice, last, setChoice, syncNow, turnOn, join }), [choice, last, setChoice, syncNow, turnOn, join]);
}

/** Loads the stamps kept on this phone and stamps what changes here, so the newest choice wins wherever it was made. */
function useKeptStamps(d: Deps, applying: { current: boolean }) {
  const kept = useRef<Kept>({});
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
    if (!was || applying.current) {
      kept.current = { ...k, sources: known };
      return;
    }
    const now = Date.now();
    kept.current = {
      ...k,
      appearance: stampChanges(was.appearance, appearance, k.appearance ?? {}, now),
      sources: stampChanges(sourceEntries(was.list, known), sourceEntries(list, known), known, now),
    };
    void save(kept.current);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- key is the content of appearance and list
  }, [key, list]);
  return { kept, key };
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
    async (mode: JoinMode) => {
      const ch = latest.current;
      const c = conn(ch.through);
      if (!c) return;
      const now = Date.now();
      const next = { ...kept.current, account: (await c.client.call("me")).owner_id };
      for (const [category, local] of await localValues(c, ch.categories, deps.current, next)) {
        const remote = await fetchSynced(c.client, category);
        // Sources are always combined: nothing listed here is removed by joining.
        next[category] = joinStamps(category === "sources" ? "mine" : mode, local, remote, next[category] ?? {}, now);
        if (category === "notifications") next.seen = local;
        if (category === "notes") next.notesSeen = local;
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
      latest.current = { ...latest.current, on: true, through, categories, joined: false };
      setChoice(latest.current);
      const c = conn(through);
      if (!c) return false;
      for (const [category, local] of await localValues(c, categories, deps.current, kept.current)) {
        if (category !== "sources" && asksWhose(first, local, await fetchSynced(c.client, category))) return true;
      }
      await join("theirs");
      return false;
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
  const own = k.notesSeen ? stampChanges(k.notesSeen, here, k.notes ?? {}, Date.now()) : (k.notes ?? {});
  const r = await syncCategory(c.client, "notes", here, own, "phone");
  const { notes_start: start, everything_seen: seen } = r.apply;
  if (start === "owner" || start === "level") await notePrefs.setStart(start);
  if (typeof seen === "boolean") await notePrefs.setFlag("notesNoticeSeen", seen);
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
async function syncRound(c: SourceConn, categories: SyncCategory[], d: Deps, k: Kept): Promise<Kept> {
  const out = { ...k };
  if (categories.includes("appearance")) {
    const r = await syncCategory(c.client, "appearance", appearanceValues(d.appearance, d.look), k.appearance ?? {}, "phone");
    const { appearance, ...look } = r.apply;
    if (appearance === "auto" || appearance === "light" || appearance === "dark") d.setAppearance(appearance);
    if (Object.keys(look).length) d.setLook(look as Partial<LookPrefs>);
    out.appearance = r.stamps;
  }
  if (categories.includes("notifications")) {
    const r = await syncNotifications(c.client, { stamps: k.notifications ?? {}, seen: k.seen }, "phone", Date.now());
    out.notifications = r.stamps;
    out.seen = r.seen;
  }
  if (await syncsNotes(c, categories)) Object.assign(out, await syncNotes(c, k));
  if (categories.includes("sources")) {
    const list = d.sources.list ?? [];
    const r = await syncCategory(c.client, "sources", sourceEntries(list, k.sources ?? {}), k.sources ?? {}, "phone");
    await applySources(d.sources, list, r.apply as Record<string, SyncedSource>);
    out.sources = r.stamps;
  }
  return out;
}

/** Adds, renames or removes the sources another device changed; a new one arrives signed out. */
async function applySources(sources: Sources, list: Source[], apply: Record<string, SyncedSource>) {
  for (const [id, v] of Object.entries(apply)) {
    const here = list.find((s) => s.id === id);
    if (isRemoved(v)) {
      if (here) await sources.remove(id);
    } else if (!here) {
      if (sourceId(v.url) === id) await sources.addSignedOut(v.url, v.name);
    } else if (v.name && v.name !== here.name) {
      await sources.rename(id, v.name);
    }
  }
}
