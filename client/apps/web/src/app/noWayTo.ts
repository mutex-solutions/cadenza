// When the browser is sure that nothing it sends can reach a server.
import { mayTry } from "@cadenza/app-state/web";

/** The browser is offline, and the server isn't one beside you, which may answer all the same. */
export const noWayTo = (baseUrl: string) => () => !mayTry(navigator.onLine, false, baseUrl, location.href);

/** The browser says it is offline, whatever server it is about. */
export const offlineNow = () => !navigator.onLine;
