/** Your canvases that have no version yet, for their rows in Yours and in a search: nobody else sees them. */
import { useEffect, useState } from "react";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { draftsFound, useDraftsVersion } from "../../app/drafts.ts";
import { useServices, useSync } from "../../app/services.tsx";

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
  useEffect(() => onChange((e) => (!e || e.kind === "draft.changed") && setChanges((n) => n + 1)), [onChange]);
  useEffect(() => {
    if (!needed) return;
    let live = true;
    client.call("drafts").then(
      (d) => live && setDrafts(d.drafts.filter((x) => !x.artifact_id)),
      () => undefined, // No drafts shown; the library itself says when the server can't be reached.
    );
    return () => {
      live = false;
    };
  }, [client, version, changes, away, needed]);
  useEffect(() => {
    if (!shown || !q) return;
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
  }, [client, version, changes, away, shown, q]);
  if (!shown) return [];
  return q ? (found?.q === q ? found.drafts : []) : drafts;
}
