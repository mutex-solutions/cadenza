import { useEffect, useState } from "react";
import type { Client } from "@cadenza/app-transport";
import { sourceHasNotes } from "../../native/notePrefs";

/** Whether a source's canvases save themselves: undefined while that is being found out. */
export function useNotesFeature(sourceId: string, client: Client): boolean | undefined {
  const [has, setHas] = useState<boolean>();
  useEffect(() => {
    let live = true;
    void sourceHasNotes(sourceId, client).then((yes) => live && setHas(yes));
    return () => {
      live = false;
    };
  }, [sourceId, client]);
  return has;
}
