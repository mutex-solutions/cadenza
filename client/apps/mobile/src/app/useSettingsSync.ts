/**
 * Settings sync on the phone (round 1, like VS Code's): when it's on, the
 * phone's appearance and its list of sources are kept on the one source it
 * syncs through, with the newest value of each setting winning. A source
 * that arrives this way shows Sign in: sign-ins never sync.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppState } from "react-native";
import { parseSyncChoice, stampChanges, syncCategory, SYNC_OFF, type Stamps, type SyncChoice, type Values } from "@cadenza/app-state";
import type { LookPrefs } from "../lib/palette";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "../native/secureStore";
import type { Appearance } from "../theme";
import type { Sources } from "./useSources";

interface SyncedSource {
  url: string;
  name: string;
}

/** The phone's appearance as synced values (the web uses the same names). */
function appearanceValues(appearance: Appearance, look: LookPrefs): Values {
  return { appearance, style: look.style, scheme: look.scheme, font: look.font, textSize: look.textSize };
}

/** The phone's sources as one synced value: the whole list, newest wins. */
function sourcesValues(list: { url: string; name: string }[]): Values {
  return { list: list.map((s) => ({ url: s.url, name: s.name })) };
}

export interface SettingsSync {
  choice: SyncChoice;
  last: number;
  setChoice(c: SyncChoice): void;
  syncNow(): Promise<void>;
}

interface Deps {
  appearance: Appearance;
  setAppearance(a: Appearance): void;
  look: LookPrefs;
  setLook(l: Partial<LookPrefs>): void;
  sources: Sources;
}

type AllStamps = Partial<Record<"appearance" | "sources", Stamps>>;

export function useSettingsSync(d: Deps): SettingsSync {
  const [choice, setChoiceState] = useState<SyncChoice>(SYNC_OFF);
  const [last, setLast] = useState(0);
  const stamps = useRef<AllStamps>({});
  const before = useRef<{ appearance: Values; sources: Values } | null>(null);
  const deps = useRef(d);
  deps.current = d;
  const applying = useRef(false);

  useEffect(() => {
    void secureStore.getItemAsync(STORE_KEYS.settingsSync).then(
      (v) => setChoiceState(parseSyncChoice(v)),
      () => undefined,
    );
    void secureStore.getItemAsync(STORE_KEYS.settingsSyncStamps).then(
      (v) => {
        try {
          stamps.current = v ? (JSON.parse(v) as AllStamps) : {};
        } catch {
          stamps.current = {};
        }
      },
      () => undefined,
    );
  }, []);

  const list = d.sources.list;
  const now = { appearance: appearanceValues(d.appearance, d.look), sources: sourcesValues(list ?? []) };
  const key = JSON.stringify(now);
  // Stamp what changed here, so the newest choice wins wherever it was made.
  useEffect(() => {
    if (list === undefined) return;
    const was = before.current;
    before.current = now;
    if (!was || applying.current) return;
    stamps.current = {
      appearance: stampChanges(was.appearance, now.appearance, stamps.current.appearance ?? {}, Date.now()),
      sources: stampChanges(was.sources, now.sources, stamps.current.sources ?? {}, Date.now()),
    };
    void secureStore.setItemAsync(STORE_KEYS.settingsSyncStamps, JSON.stringify(stamps.current)).catch(() => undefined);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- key is now's content
  }, [key, list]);

  const syncNow = useCallback(async () => {
    if (!choice.on) return;
    applying.current = true;
    try {
      stamps.current = await syncRound(choice, deps.current, stamps.current);
      await secureStore.setItemAsync(STORE_KEYS.settingsSyncStamps, JSON.stringify(stamps.current)).catch(() => undefined);
      setLast(Date.now());
    } finally {
      applying.current = false;
    }
  }, [choice]);

  // Sync when turned on, after a change here (a moment later), and when the app comes back.
  useEffect(() => {
    if (!choice.on) return;
    const t = setTimeout(() => void syncNow().catch(() => undefined), 1500);
    return () => clearTimeout(t);
  }, [choice.on, key, syncNow]);
  useEffect(() => {
    const sub = AppState.addEventListener("change", (s) => s === "active" && void syncNow().catch(() => undefined));
    return () => sub.remove();
  }, [syncNow]);

  const setChoice = useCallback((c: SyncChoice) => {
    setChoiceState(c);
    void secureStore.setItemAsync(STORE_KEYS.settingsSync, JSON.stringify(c)).catch(() => undefined);
  }, []);
  return useMemo(() => ({ choice, last, setChoice, syncNow }), [choice, last, setChoice, syncNow]);
}

/** syncRound syncs each chosen category through the chosen source, applies what's newer there, and returns the new stamps. */
async function syncRound(choice: SyncChoice, d: Deps, stamps: AllStamps): Promise<AllStamps> {
  const conn = Object.values(d.sources.conns).find((c) => c.source.url === choice.through && c.signedIn);
  if (!conn) return stamps;
  const out = { ...stamps };
  if (choice.categories.includes("appearance")) {
    const r = await syncCategory(conn.client, "appearance", appearanceValues(d.appearance, d.look), stamps.appearance ?? {}, "phone");
    const { appearance, ...look } = r.apply;
    if (appearance === "auto" || appearance === "light" || appearance === "dark") d.setAppearance(appearance);
    if (Object.keys(look).length) d.setLook(look as Partial<LookPrefs>);
    out.appearance = r.stamps;
  }
  if (choice.categories.includes("sources")) {
    const r = await syncCategory(conn.client, "sources", sourcesValues(d.sources.list ?? []), stamps.sources ?? {}, "phone");
    for (const src of (r.apply.list ?? []) as SyncedSource[]) await d.sources.addSignedOut(src.url, src.name);
    out.sources = r.stamps;
  }
  return out;
}
