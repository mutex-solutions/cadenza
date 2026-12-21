import { useEffect } from "react";
import { artifactOpened } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

/**
 * Puts an artifact in Recently viewed once its title is known; a rename updates the entry. Its kind line comes from
 * its library row when the list shows it.
 */
export function useRememberOpened(id: string, title: string | undefined): void {
  const { recent, source, sources } = useServices();
  useEffect(() => {
    if (!title) return;
    const where = source?.name ?? sources.getState().homeName;
    const origin = source ? new URL(source.url).origin : location.origin;
    recent.opened(artifactOpened({ source: source?.id ?? "", origin, where, id, title }));
  }, [recent, source, sources, id, title]);
}
