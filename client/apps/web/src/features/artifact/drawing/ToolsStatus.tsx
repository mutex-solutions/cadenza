// Both the editor and its canvas load on first use.
import { useSyncExternalStore } from "react";
import { S } from "@cadenza/strings";
import { getServer, getTrouble, onTrouble, retryChunks } from "../../../app/staleChunks.ts";

export function ToolsStatus() {
  const away = useSyncExternalStore(onTrouble, getServer);
  const reload = useSyncExternalStore(onTrouble, getTrouble) === "reload";
  const text = S.drawing;
  // Trying again gets nothing: EditorWindow offers the reload.
  if (reload) return null;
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
