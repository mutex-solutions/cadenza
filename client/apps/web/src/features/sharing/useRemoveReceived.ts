/**
 * Remove from my library, for a copy someone sent you; undefined on your own work and on a server that can't do it. A
 * failure is a message, unless the caller says it.
 */
import { useEffect, useState } from "react";
import { canRemoveReceived, removeReceived, showDeleted } from "@cadenza/app-state";
import { errorLine } from "@cadenza/app-transport";
import { useServices } from "../../app/services.tsx";

type Copy = { id: string; title?: string };

export function useRemoveReceived(
  received: boolean,
  changed?: (id: string) => void,
): ((copy: Copy, failed?: (e: unknown) => void) => Promise<void>) | undefined {
  const { client, library, toaster } = useServices();
  const [can, setCan] = useState(false);
  useEffect(() => {
    let live = true;
    if (received) void canRemoveReceived(client).then((yes) => live && setCan(yes));
    return () => {
      live = false;
    };
  }, [client, received]);
  if (!received || !can) return undefined;
  return async ({ id, title }, failed) => {
    const toast = (text: string, undo?: () => void) => toaster.show(text, undo);
    try {
      const out = await removeReceived(client, id, title);
      library.removed(id);
      changed?.(id);
      showDeleted(out, toast, () => {
        library.returned(id);
        changed?.(id);
      });
    } catch (e) {
      if (failed) failed(e);
      else toast(errorLine(e));
    }
  };
}
