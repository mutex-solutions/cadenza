/** Your canvases that have no version yet, for their rows in Yours and in a search: nobody else sees them. */
import { useEffect, useState } from "react";
import { nextTryIn } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { countDrafts, useDraftsVersion } from "../../app/drafts.ts";
import { useServices, useSync, type Services } from "../../app/services.tsx";
import { useStill } from "../../app/still.ts";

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
  const [found, setFound] = useState<{ q: string; drafts: DraftSummary[] }>();
  const none = empty.get(client) === version;
  // An artifact opened from a search brings a new list: what the last one learned still holds.
  const skip = !!q && none;
  useEffect(() => watch({ client, onChange }), [client, onChange]);
  useEffect(() => onChange((e) => (!e || e.kind === "draft.changed") && setChanges((n) => n + 1)), [onChange]);
  useEffect(() => {
    // Also while a search or a filter hides them: they count in the size of the library.
    if (skip) return;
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
  }, [client, version, changes, away, skip]);
  useEffect(() => {
    if (!shown || !q || none) return;
    let live = true;
    const search = () => {
      client.call("drafts", { query: { q } }).then(
        // A server before 0.3.15 lists them all.
        (d) => {
          if (!live) return;
          setFound({ q, drafts: d.searched ? d.drafts : [] });
        },
        (e: unknown) => {
          if (live && e instanceof ApiError && e.rateLimited) timer = setTimeout(search, nextTryIn(e, 1000));
        },
      );
    };
    let timer = setTimeout(search, 150);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [client, version, changes, away, shown, q, none]);
  let rows = q ? (found?.q === q ? found.drafts : []) : drafts;
  if (!shown || (q && none)) rows = [];
  const [all, here] = [drafts.length, rows.length];
  useEffect(() => countDrafts(client, { all, q, found: here }), [client, all, q, here]);
  useEffect(() => () => countDrafts(client), [client]);
  return useStill(rows);
}
