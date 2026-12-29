import { useCallback, useSyncExternalStore } from "react";
import { linkOpened, pageFrom, whenPages } from "@cadenza/app-state";
import { useServices } from "./services.tsx";

/** The page of a copy or a public page that this source links to; null when the link is no page of its own. */
export function useCopyPage(link: string | undefined, title = ""): ReturnType<typeof linkOpened> {
  const { client } = useServices();
  const subscribe = useCallback((changed: () => void) => (link ? whenPages(client, changed) : () => {}), [client, link]);
  const its = useSyncExternalStore(subscribe, () => !!link && pageFrom(client, link));
  return its && link ? linkOpened(link, title) : null;
}
