// What each source's server says it is.
import { useEffect, useState } from "react";
import { askVersion, HOSTED_URL, sourceId, type Source, type SourcesLibraryStore } from "@cadenza/app-state";
import type { SourceStore } from "../lib/sourceStore";
import { versionOlder } from "../lib/versionOlder";
import { runningVersion } from "../native/appVersion";
import type { SourceConn } from "./connections";

/** What the sources' servers said of themselves. */
export interface SourceAbout {
  /** Each source's mode as the band and Settings name it ("Local", "Public", "Hosted"), once known. */
  modes: Record<string, string>;
  /** The first source whose server has Cadenza Hosted turned off, so the app doesn't offer it; undefined when none does. */
  hostedOffBy: Source | undefined;
  /** The first source whose server needs a newer app than this one; undefined when none does. */
  updateFor: Source | undefined;
}

type Library = Pick<SourcesLibraryStore, "getState" | "subscribe" | "setMode">;

/**
 * Asks each source's server what it is: its mode, so a Public server shows as "Public" rather than a guessed "Local",
 * whether it has Cadenza Hosted turned off, and the oldest app it serves. One that gave no answer is asked again when
 * the library reaches it, and after a pull. The library gets the mode without loading anew.
 */
export function useSourceModes(
  list: Source[] | undefined,
  conns: Record<string, SourceConn>,
  library: Library,
  store: SourceStore,
): SourceAbout {
  const [modes, setModes] = useState<Record<string, string>>({});
  const [hostedOff, setHostedOff] = useState<Record<string, boolean>>({});
  const [minApp, setMinApp] = useState<Record<string, string>>({});
  useEffect(() => {
    let live = true;
    const waiting = new Map(Object.entries(conns));
    const asking = new Set<string>();
    const due = new Set(waiting.keys());
    const ask = () => {
      for (const id of due) {
        const c = waiting.get(id);
        if (!c || asking.has(id)) continue;
        due.delete(id);
        asking.add(id);
        void askVersion(c.client)
          .then(
            (v) => {
              waiting.delete(id);
              if (!live) return;
              // The first start after an upgrade may already be signed in. Never replace a known id here.
              if (c.signedIn && v.server_id) void store.rememberServer(id, v.server_id, true).catch(() => undefined);
              setMinApp((m) => (m[id] === v.min_app_version ? m : { ...m, [id]: v.min_app_version }));
              // The hosted service is known by name; it has no mode to show.
              if (id === sourceId(HOSTED_URL)) return;
              setModes((m) => (m[id] === modeLabel(v.mode) ? m : { ...m, [id]: modeLabel(v.mode) }));
              setHostedOff((m) => (!!m[id] === (v.hosted_off === true) ? m : { ...m, [id]: v.hosted_off === true }));
            },
            () => undefined,
          )
          .finally(() => {
            asking.delete(id);
            if (live) ask();
          });
      }
    };
    let before = library.getState();
    const unsubscribe = library.subscribe(() => {
      const now = library.getState();
      const pulled = before.refreshing && !now.refreshing;
      for (const l of now.allLibs) {
        const { id } = l.source;
        const was = before.allLibs.find((x) => x.source.id === id);
        if (waiting.has(id) && l.reachable && (pulled || was?.reachable === false)) due.add(id);
      }
      before = now;
      ask();
    });
    ask();
    return () => {
      live = false;
      unsubscribe();
    };
  }, [conns, library, store]);
  useEffect(() => {
    for (const [id, mode] of Object.entries(modes)) library.setMode(id, mode);
  }, [library, modes]);
  return {
    modes,
    hostedOffBy: list?.find((s) => hostedOff[s.id]),
    updateFor: list?.find((s) => versionOlder(runningVersion(), minApp[s.id])),
  };
}

function modeLabel(mode: string): string {
  return mode ? mode.charAt(0).toUpperCase() + mode.slice(1) : "Local";
}
