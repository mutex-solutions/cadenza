/** Your drafts of new canvases, for their rows in Yours (they have no artifact until you publish). */
import { useEffect, useState } from "react";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

/** Loads once per mount: drafts change only in the editor, which you leave to come back here. */
export function useDrafts(): DraftSummary[] {
  const { client } = useServices();
  const [drafts, setDrafts] = useState<DraftSummary[]>([]);
  useEffect(() => {
    let live = true;
    client.call("drafts").then(
      (d) => live && setDrafts(d.drafts.filter((x) => !x.artifact_id)),
      () => undefined, // No drafts shown; the library itself says when the server can't be reached.
    );
    return () => {
      live = false;
    };
  }, [client]);
  return drafts;
}
