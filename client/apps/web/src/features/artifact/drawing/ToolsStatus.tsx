// Both the editor and its canvas load on first use.
import { useSyncExternalStore } from "react";
import { S } from "@cadenza/strings";
import { getServer, onTrouble, retryChunks } from "../../../app/staleChunks.ts";

export function ToolsStatus() {
  const away = useSyncExternalStore(onTrouble, getServer);
  const text = S.drawing;
  return (
    <div className="draw-wait" role="status">
      <strong>{away ? text.unavailable : text.getting}</strong>
      <span>{away ? text.safe : text.first}</span>
      {away && (
        <button className="cz-btn" onClick={retryChunks}>
          {text.retry}
        </button>
      )}
    </div>
  );
}
