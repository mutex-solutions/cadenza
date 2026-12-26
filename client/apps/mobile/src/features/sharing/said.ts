/** What Share says after a press. The app's own message lies under an open sheet, so the sheet shows it too. */
import { createContext, useContext, useEffect, useLayoutEffect, useState } from "react";
import { beginLinkCopy } from "@cadenza/app-state";
import { TOAST_MS } from "../../app/useToast";
import { useShell } from "../../app/shell";

/** Shows a line in the open sheet; does nothing where no sheet listens. */
export const SaidContext = createContext<SheetActions | null>(null);

/** Says something: to a screen reader and under the sheet as everywhere in the app, and in the sheet while it is open. */
export function useSay(): (text: string) => void {
  const { toast } = useShell();
  const show = useContext(SaidContext);
  return (text) => {
    toast(text);
    show?.say(text);
  };
}

interface SheetActions {
  say: (text: string) => void;
  beginCopy: () => () => boolean;
  cancelCopy: () => void;
}

/** The line a sheet shows, for as long as the app's own message stays. */
export function useSaid(source: string, id: string | null): [string, SheetActions] {
  const [said, setSaid] = useState({ text: "" });
  // A press in another tab supersedes the first, but switching tabs alone does not.
  const [actions] = useState(() => {
    let pending: ReturnType<typeof beginLinkCopy> | undefined;
    return {
      say: (text: string) => setSaid({ text }),
      beginCopy: () => {
        pending = beginLinkCopy();
        return pending.current;
      },
      cancelCopy: () => pending?.cancel(),
    };
  });
  useLayoutEffect(() => actions.cancelCopy, [actions, source, id]);
  useEffect(() => {
    if (!said.text) return;
    const gone = setTimeout(() => setSaid({ text: "" }), TOAST_MS);
    return () => clearTimeout(gone);
  }, [said]);
  return [said.text, actions];
}
