import { useEffect, useState } from "react";
import { followSessions } from "@cadenza/app-state";
import { ApiError, type SyncEngine } from "@cadenza/app-transport";
import { errorText } from "../../context";

// With a saved artifact on screen, the saved line says the source is out of reach: no error to outlast it. One that
// was gone and is back has none either.
function shownError(failure: unknown, has: boolean): string {
  const quiet = failure === undefined || (has && failure instanceof ApiError && (failure.offline || failure.kind === "not_found"));
  return quiet ? "" : errorText(failure);
}

/** Opens an artifact and follows its sessions. What failed is said, and one out of reach opens once its source is back. */
export function useOpened(sync: SyncEngine, id: string, { has, offline }: { has: boolean; offline: boolean }) {
  const [failure, setFailure] = useState<unknown>();
  useEffect(() => {
    sync.openThread(id).catch(setFailure);
  }, [sync, id]);
  useEffect(() => followSessions(sync, id), [sync, id]);
  // One that wasn't saved loads by itself once the source is back.
  const unreached = !has && failure instanceof ApiError && failure.offline;
  useEffect(() => {
    if (unreached && !offline) sync.openThread(id).then(() => setFailure(undefined), setFailure);
  }, [sync, id, unreached, offline]);
  return { error: shownError(failure, has), unreached, setFailure };
}
