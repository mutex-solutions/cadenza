import { useEffect, useState } from "react";
import { canRemoveReceived, removeReceived, showDeleted } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";

/**
 * Remove from my library, with Undo, for a copy someone sent you on this source; undefined without a client (nothing
 * received is open) and on a server that can't do it. Answers whether it was removed. onChange hears of it, and of Undo.
 */
export function useRemoveReceived(client: Client | undefined, source: string, onChange?: (source: string) => void) {
  const { sources, toast } = useShell();
  const [can, setCan] = useState(false);
  useEffect(() => {
    let live = true;
    setCan(false);
    if (client) void canRemoveReceived(client).then((yes) => live && setCan(yes));
    return () => {
      live = false;
    };
  }, [client]);
  if (!client || !can) return undefined;
  return async (id: string, title: string): Promise<boolean> => {
    try {
      const out = await removeReceived(client, id, title);
      sources.library.removed(source, id);
      onChange?.(source);
      showDeleted(out, toast, () => {
        sources.library.returned(source, id);
        onChange?.(source);
      });
      return true;
    } catch (e) {
      toast(errorText(e));
      return false;
    }
  };
}
