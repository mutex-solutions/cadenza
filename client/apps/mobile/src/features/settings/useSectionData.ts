import { useCallback, useEffect, useState } from "react";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { useLoadError } from "./settingsErrors";

/**
 * A Settings section's data from the server, loaded again after each action, with the action's busy and error state.
 * fetch must keep its identity between renders (useCallback).
 */
export function useSectionData<T>(key: string, fetch: () => Promise<T>) {
  const { toast } = useShell();
  const [data, setData] = useState<T | null>(null);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const ownError = useLoadError(key, loadError);

  const load = useCallback(async () => {
    try {
      setData(await fetch());
      setLoadError("");
    } catch (e) {
      setLoadError(errorText(e));
    }
  }, [fetch]);
  useEffect(() => {
    void load();
  }, [load]);

  /** Runs f, says done in a toast and loads again; a failure shows in error. */
  async function act(f: () => Promise<unknown>, done: string) {
    setBusy(true);
    setError("");
    try {
      await f();
      toast(done);
      await load();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  return { data, ownError, busy, error, setError, act };
}
