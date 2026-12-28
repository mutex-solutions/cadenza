// When the browser is sure that nothing it sends can reach a server.
import type { mayTry } from "@cadenza/app-state/web";

/** Knows which servers are near enough to answer an offline device. It comes with the first later file (laterCalls.ts). */
let tries: typeof mayTry | undefined;
export const learnNear = (rule: typeof mayTry | undefined): void => void (tries = rule);

/** The browser is offline, and the server isn't one beside you, which may answer all the same. */
export const noWayTo = (baseUrl: string) => () => !!tries && !tries(navigator.onLine, false, baseUrl, location.href);

/** The browser says it is offline, whatever server it is about. */
export const offlineNow = () => !navigator.onLine;
