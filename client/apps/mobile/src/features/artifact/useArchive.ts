import { useCallback } from "react";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { movedInLibrary } from "../library/useArchived";

/** Archives the open artifact or brings it back, with Undo in the message. */
export function useArchive(id: string | undefined, onChanged: () => void): (on: boolean) => void {
  const { client, sourceId } = useApp();
  const { toast, sources } = useShell();
  return useCallback(
    (on: boolean) => {
      if (!id) return;
      const set = async (archived: boolean) => {
        try {
          await client.call("thread-status", { params: { id }, body: { status: archived ? "archived" : "active" } });
          movedInLibrary(sources, sourceId, id, archived);
          onChanged();
          toast(archived ? S.toast.archived : S.toast.restored, () => void set(!archived));
        } catch (err) {
          toast(errorText(err));
        }
      };
      void set(on);
    },
    [client, sourceId, sources, toast, id, onChanged],
  );
}
