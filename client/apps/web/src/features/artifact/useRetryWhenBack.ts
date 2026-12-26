import { useEffect, useRef } from "react";
import { useSync } from "../../app/services.tsx";

/** Loads a page again when the browser is back online, and one that failed when the server answers again. */
export function useRetryWhenBack(failed: boolean, retry: () => void): void {
  useEffect(() => {
    window.addEventListener("online", retry);
    return () => window.removeEventListener("online", retry);
  }, [retry]);
  const connection = useSync((s) => s.connection);
  const wasDown = useRef(false);
  useEffect(() => {
    if (connection === "offline") wasDown.current = true;
    else if (wasDown.current && connection !== "connecting") {
      wasDown.current = false;
      if (failed) retry();
    }
  }, [connection, failed, retry]);
}
