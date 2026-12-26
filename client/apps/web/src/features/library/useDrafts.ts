/** Your canvases that have no version yet, for their rows in Yours: nobody else sees them. */
import { useEffect, useState } from "react";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { useDraftsVersion } from "../../app/drafts.ts";
import { useServices, useSync } from "../../app/services.tsx";

/**
 * Loads the drafts, and again after one is saved, discarded or published or gets its first version, here or on another
 * device, or when the server can be reached again.
 */
export function useDrafts(shown: boolean): DraftSummary[] {
  const { client, onChange } = useServices();
  const version = useDraftsVersion();
  const away = useSync((s) => s.connection === "offline");
  const [changes, setChanges] = useState(0);
  const [drafts, setDrafts] = useState<DraftSummary[]>([]);
  // A search can hide rows we will show again offline. Keep those rows current, but don't start a hidden list.
  const needed = shown || drafts.length > 0;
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
  return shown ? drafts : [];
}
