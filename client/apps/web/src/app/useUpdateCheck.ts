import { useCallback, useEffect, useState } from "react";
import { updateCheckStaleIn } from "@cadenza/app-state/web";
import type { UpdateCheck } from "@cadenza/app-transport/api";
import { useServices } from "./services.tsx";
import { useLatest } from "./useLatest.ts";

/**
 * The daily update check as the server has it, for admins: read again when this tab is back in front and when what it
 * says is no longer true. `show` takes a change's answer, which older reads can't replace; `settle` is for a change
 * that failed: until the server says what holds now, nothing is known.
 */
export function useUpdateCheck(admin: boolean) {
  const { client } = useServices();
  const [check, setCheck] = useState<UpdateCheck | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [reads, setReads] = useState(0);
  const begin = useLatest();
  const read = useCallback(
    (forget: boolean) => {
      const latest = begin();
      const done = (c: UpdateCheck | null, e: unknown) => {
        if (!latest()) return;
        if (c || forget) setCheck(c);
        setError(e);
        setReads((n) => n + 1);
      };
      client.call("update-check").then(
        (c) => done(c, null),
        (e: unknown) => done(null, e),
      );
    },
    [client, begin],
  );
  const load = useCallback(() => read(false), [read]);
  const settle = useCallback(() => read(true), [read]);
  const show = useCallback(
    (c: UpdateCheck) => {
      begin();
      setCheck(c);
    },
    [begin],
  );
  useEffect(() => {
    if (!admin) return;
    load();
    const visible = () => document.visibilityState === "visible" && load();
    window.addEventListener("focus", load);
    document.addEventListener("visibilitychange", visible);
    return () => {
      window.removeEventListener("focus", load);
      document.removeEventListener("visibilitychange", visible);
    };
  }, [admin, load]);
  useEffect(() => {
    const wait = admin && check ? updateCheckStaleIn(check) : undefined;
    if (wait === undefined) return;
    const t = setTimeout(load, wait);
    return () => clearTimeout(t);
  }, [admin, check, reads, load]); // reads: also after one that failed
  return { check, error, load, show, settle };
}
