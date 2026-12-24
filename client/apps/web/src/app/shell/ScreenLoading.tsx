import { useSyncExternalStore } from "react";
import { S } from "@cadenza/strings";
import { isWaiting, onWaiting } from "../staleChunks.ts";

export function LoadFailed() {
  return (
    <>
      <p>{S.app.loadFailed}</p>
      <button type="button" className="btn" onClick={() => window.location.reload()}>
        {S.app.reload}
      </button>
    </>
  );
}

/** In place of a screen that loads; it says so when the server can't be reached, and the screen still comes by itself. */
export function ScreenLoading() {
  return useSyncExternalStore(onWaiting, isWaiting) ? (
    <div className="lib-msg" role="alert">
      <LoadFailed />
    </div>
  ) : (
    <p className="muted lib-msg">{S.app.loading}</p>
  );
}
