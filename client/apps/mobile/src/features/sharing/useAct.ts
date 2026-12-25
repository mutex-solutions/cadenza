/** One server action at a time for a Share card: busy while it runs, then why it failed. */
import { useState } from "react";
import { errorText } from "../../context";

export function useAct(onDone: () => void) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function run(f: () => Promise<unknown>): Promise<boolean> {
    setBusy(true);
    setError("");
    try {
      await f();
      onDone();
      return true;
    } catch (e) {
      setError(errorText(e));
      return false;
    } finally {
      setBusy(false);
    }
  }
  return { busy, error, run, forget: () => setError("") };
}
