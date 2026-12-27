import { useCallback } from "react";
import { useApp } from "../../context";
import { useSetArchived } from "../library/useArchived";

/** Archives the open artifact or brings it back, with Undo in the message. */
export function useArchive(id: string | undefined, onChanged: () => void): (on: boolean) => void {
  const app = useApp();
  const set = useSetArchived(app, onChanged);
  return useCallback(
    (on: boolean) => {
      if (id) set(app.sourceId, id, on);
    },
    [set, app.sourceId, id],
  );
}
