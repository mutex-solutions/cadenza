// Only a signed-in browser needs to follow the server's change log.
import { SyncEngine } from "@cadenza/app-transport";

export { heard } from "./heard.ts";

type Options = ConstructorParameters<typeof SyncEngine>[0];

/** How changes on the server arrive: what a test gives, or the browser's own stream; null where there is none. */
function liveStream(given: Options["eventSource"]): Options["eventSource"] {
  if (given !== undefined) return given;
  return typeof EventSource === "function" ? (url: string) => new EventSource(url, { withCredentials: true }) : null;
}

export function connect(options: Options) {
  return new SyncEngine({ ...options, eventSource: liveStream(options.eventSource) });
}
