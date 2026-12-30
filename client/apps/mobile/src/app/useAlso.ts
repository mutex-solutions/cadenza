/**
 * What adding a source also asked for, in the same step: sync this phone's settings through it, and publish public
 * links there. A Local source the phone is signed in to is what publishes; the phone tells it and the new source to
 * connect, so nobody types a code. It runs once the phone is signed in to the new source.
 */
import { useCallback, useEffect, useState } from "react";
import { sourceWords, connectSources, type Source } from "@cadenza/app-state";
import { errorText } from "../context";
import type { SourceConn } from "./connections";
import { useShell, type Shell } from "./shell";
import type { Sources } from "./useSources";

export interface Also {
  sync: boolean;
  publish: boolean;
}

export const NO_ALSO: Also = { sync: false, publish: false };

/** The signed-in Local sources: the ones that can publish their public links on a Public source. */
export function publishers(sources: Pick<Sources, "conns" | "modes">): SourceConn[] {
  return Object.values(sources.conns).filter((c) => c.signedIn && sources.modes[c.source.id] === "Local");
}

type Deps = Pick<Shell, "sources" | "settingsSync" | "nav" | "toast">;

async function apply(source: Source, also: Also, to: SourceConn, d: Deps): Promise<void> {
  if (also.publish) {
    const from = publishers(d.sources).filter((c) => c.source.id !== source.id);
    const name = sourceWords(d.sources.list, source);
    const failed: string[] = [];
    for (const c of from) await connectSources(c.client, to.client, source.url).catch(() => failed.push(c.source.name));
    if (failed.length) d.toast(`Couldn't set up publishing on ${name}. Connect it under Settings → Sharing.`);
    else if (from.length) d.toast(`You can now publish on ${name}`);
  }
  const sync = d.settingsSync;
  if (!also.sync || !sync || (sync.choice.on && sync.choice.through === source.url)) return;
  try {
    // The source already holds other settings: Settings sync asks whose to keep.
    if (await sync.turnOn(source.url, sync.choice.categories)) d.nav({ type: "push", screen: { name: "setting", page: "sync" } });
  } catch (e) {
    d.toast(errorText(e));
  }
}

/** useAlso answers the function to call with a source just added and what else it is for. */
export function useAlso(): (source: Source, also: Also) => void {
  const shell = useShell();
  const [pending, setPending] = useState<{ source: Source; also: Also } | null>(null);
  const to = pending ? shell.sources.conns[pending.source.id] : undefined;
  useEffect(() => {
    if (!pending || !to?.signedIn) return;
    setPending(null);
    void apply(pending.source, pending.also, to, shell);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- runs once, when the phone is signed in to the new source
  }, [pending, to]);
  return useCallback((source, also) => {
    if (also.sync || also.publish) setPending({ source, also });
  }, []);
}
