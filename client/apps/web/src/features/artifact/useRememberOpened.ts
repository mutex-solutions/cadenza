import { useEffect } from "react";
import { artifactOpened, openedWhat } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

/** Puts an artifact in Recently viewed once its title is known; a rename or its kind line arriving updates the entry. */
export function useRememberOpened(id: string, title: string | undefined, row: LibraryItem | undefined): void {
  const { recent, source, sources } = useServices();
  const what = openedWhat(row);
  useEffect(() => {
    if (!title) return;
    const where = source?.name ?? sources.getState().homeName;
    const origin = source ? new URL(source.url).origin : location.origin;
    recent.opened(artifactOpened({ source: source?.id ?? "", origin, where, id, title, what }));
  }, [recent, source, sources, id, title, what]);
}
