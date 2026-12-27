import { errorLine } from "@cadenza/app-transport";
import { useCallback } from "react";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";

/** Archives an artifact or brings it back, with Undo in the message. */
export function useArchive(id: string): (on: boolean) => void {
  const { client, library, toaster } = useServices();
  return useCallback(
    (on: boolean) => {
      const set = async (archived: boolean) => {
        await client.call("thread-status", { params: { id }, body: { status: archived ? "archived" : "active" } });
        library.archived(id, archived);
      };
      set(on).then(
        () => toaster.show(on ? S.toast.archived : S.toast.restored, () => void set(!on).catch(() => undefined)),
        (e: unknown) => toaster.show(errorLine(e)),
      );
    },
    [client, library, toaster, id],
  );
}
