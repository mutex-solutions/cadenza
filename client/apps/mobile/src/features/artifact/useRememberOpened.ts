import { useEffect } from "react";
import { artifactOpened, rowWhat, type RowItem } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { useApp } from "../../context";

/** Puts an artifact in Recently viewed once its title is known; a rename or its kind line arriving updates the entry. */
export function useRememberOpened(id: string, title: string | undefined, row: RowItem | undefined): void {
  const { recent, sources } = useShell();
  const { sourceId, serverUrl } = useApp();
  const where = sources.conns[sourceId]?.source.name ?? new URL(serverUrl).host;
  const what = row ? rowWhat(row) : "";
  useEffect(() => {
    if (!title || !recent) return;
    recent.opened(artifactOpened({ source: sourceId, origin: new URL(serverUrl).origin, where, id, title, what }));
  }, [recent, sourceId, serverUrl, where, id, title, what]);
}
