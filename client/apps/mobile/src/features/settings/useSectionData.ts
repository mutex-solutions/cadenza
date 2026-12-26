import { useCallback, useEffect, useState } from "react";
import { newestOnly } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { useSourceChanges } from "../sources/useSourceChanges";
import { useLoadError } from "./settingsErrors";

/**
 * A Settings section's data from the server, loaded again after each action, each change on the source whose kind is
 * in changedBy, and when changes may have been missed; with the action's busy and error state.
 * fetch must keep its identity between renders (useCallback).
 */
export function useSectionData<T>(key: string, fetch: () => Promise<T>, ...changedBy: string[]) {
  const { toast } = useShell();
  const [data, setData] = useState<T | null>(null);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const ownError = useLoadError(key, loadError);

  const [ask] = useState(newestOnly);
  const load = useCallback(async () => {
    const newest = ask();
    try {
      const got = await fetch();
      if (!newest()) return;
      setData(got);
      setLoadError("");
    } catch (e) {
      if (newest()) setLoadError(errorText(e));
    }
  }, [fetch, ask]);
  useEffect(() => {
    void load();
  }, [load]);
  useSourceChanges(
    (kind) => changedBy.includes(kind),
    () => void load(),
  );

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
  return { data, ownError, busy, error, setError, act, reload: load };
}
