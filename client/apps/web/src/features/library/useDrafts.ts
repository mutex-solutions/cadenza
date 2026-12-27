/** Your canvases that have no version yet, for their rows in Yours and in a search: nobody else sees them. */
import { useEffect, useState } from "react";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { draftsFound, useDraftsVersion } from "../../app/drafts.ts";
import { useServices, useSync, type Services } from "../../app/services.tsx";

/** The servers whose list had none, and at which version of it: until something changes, a search has nothing to ask for. */
const empty = new WeakMap<object, number>();
const watched = new WeakSet<object>();
/** Another device may write a note while no list is on the screen, so this listens as long as the server's client lives. */
function watch({ client, onChange }: Pick<Services, "client" | "onChange">) {
  if (watched.has(client)) return;
  watched.add(client);
  onChange((e) => (!e || e.kind === "draft.changed") && empty.delete(client));
}

/**
 * Loads the drafts, and again after one is saved, discarded or published or gets its first version, here or on another
 * device, or when the server can be reached again. With q only those with its words: the server's search has a canvas
 * from its first version on.
 */
export function useDrafts(shown: boolean, q: string): DraftSummary[] {
  const { client, onChange } = useServices();
  const version = useDraftsVersion();
  const away = useSync((s) => s.connection === "offline");
  const [changes, setChanges] = useState(0);
  const [drafts, setDrafts] = useState<DraftSummary[]>([]);
  // A search can hide rows we will show again offline. Keep those rows current, but don't start a hidden list.
  const needed = (shown && !q) || drafts.length > 0;
  const [found, setFound] = useState<{ q: string; drafts: DraftSummary[] }>();
  const none = empty.get(client) === version;
  useEffect(() => watch({ client, onChange }), [client, onChange]);
  useEffect(() => onChange((e) => (!e || e.kind === "draft.changed") && setChanges((n) => n + 1)), [onChange]);
  useEffect(() => {
    if (!needed) return;
    let live = true;
    client.call("drafts").then(
      (d) => {
        if (!live) return;
        const own = d.drafts.filter((x) => !x.artifact_id);
        setDrafts(own);
        if (own.length) empty.delete(client);
        else empty.set(client, version);
      },
      () => undefined, // No drafts shown; the library itself says when the server can't be reached.
    );
    return () => {
      live = false;
    };
  }, [client, version, changes, away, needed]);
  useEffect(() => {
    if (!shown || !q || none) return;
    let live = true;
    const timer = setTimeout(() => {
      client.call("drafts", { query: { q } }).then(
        // A server before 0.3.15 lists them all.
        (d) => {
          if (!live) return;
          const drafts = d.searched ? d.drafts : [];
          setFound({ q, drafts });
          draftsFound(q, drafts.length);
        },
        () => undefined,
      );
    }, 150);
    return () => {
      live = false;
      clearTimeout(timer);
      draftsFound("", 0);
    };
  }, [client, version, changes, away, shown, q, none]);
  if (!shown || (q && none)) return [];
  return q ? (found?.q === q ? found.drafts : []) : drafts;
}
