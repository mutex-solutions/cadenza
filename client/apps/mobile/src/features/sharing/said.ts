/** What Share says after a press. The app's own message lies under an open sheet, so the sheet shows it too. */
import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { TOAST_MS } from "../../app/useToast";
import { useShell } from "../../app/shell";

/** Shows a line in the open sheet; does nothing where no sheet listens. */
export const SaidContext = createContext<(text: string) => void>(() => undefined);

/** Says something: to a screen reader and under the sheet as everywhere in the app, and in the sheet while it is open. */
export function useSay(): (text: string) => void {
  const { toast } = useShell();
  const show = useContext(SaidContext);
  return (text) => {
    toast(text);
    show(text);
  };
}

/** The line a sheet shows, for as long as the app's own message stays. */
export function useSaid(): [string, (text: string) => void] {
  const [said, setSaid] = useState({ text: "" });
  useEffect(() => {
    if (!said.text) return;
    const gone = setTimeout(() => setSaid({ text: "" }), TOAST_MS);
    return () => clearTimeout(gone);
  }, [said]);
  return [said.text, useCallback((text: string) => setSaid({ text }), [])];
}
