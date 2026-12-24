import { useSyncExternalStore } from "react";
import { S } from "@cadenza/strings";
import { getTrouble, onTrouble } from "./staleChunks.ts";

const TEXT = { away: S.app.away, elsewhere: S.app.elsewhere, reload: S.app.needsReload };

/** One message for every screen, dialog and diagram that waits for the server; a screen reader says it once. */
export function ServerAway() {
  const trouble = useSyncExternalStore(onTrouble, getTrouble);
  return (
    <div className={`toast away${trouble ? " on" : ""}`} role="status">
      {trouble && (
        <>
          <span>{TEXT[trouble]}</span>
          <button type="button" onClick={() => window.location.reload()}>
            {S.app.reload}
          </button>
        </>
      )}
    </div>
  );
}
