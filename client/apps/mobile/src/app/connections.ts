import { sourceApiUrl, type Source } from "@cadenza/app-state";
import { createClient, memoryStorage, SyncEngine, type Client } from "@cadenza/app-transport";
import { FileUrlCache } from "../lib/fileUrls";
import { sourceAuth } from "../lib/sourceAuth";
import type { SourceToken } from "../lib/sourceStore";

/** How often a source is checked for changes while the app is on screen; push covers the rest. */
const POLL_MS = 5000;

/** Everything the screens use to talk to one source. */
export interface SourceConn {
  source: Source;
  signedIn: boolean;
  client: Client;
  /** Thread data and the change feed (polling: React Native has no EventSource). */
  sync: SyncEngine;
  files: FileUrlCache;
  /** The server's id for this phone when it was approved in Local mode, if known. */
  trustedDeviceId?: string;
}

export interface ConnectDeps {
  token: (id: string) => SourceToken | null;
  saveToken: (id: string, t: SourceToken) => Promise<void>;
  /** A 401: the source shows as signed out. */
  onSignedOut: (id: string) => void;
  /** A change on the source, with the event's kind: the library reloads it. */
  onChange: (id: string, kind: string) => void;
}

/** connect builds one source's client, change feed and file links. */
export function connect(source: Source, d: ConnectDeps): SourceConn {
  // The hosted service answers on its API host, not the web address the source is known by.
  const api = sourceApiUrl(source.url);
  const auth = sourceAuth({
    origin: api,
    get: () => d.token(source.id),
    save: (t) => d.saveToken(source.id, t),
    fetch: (input, init) => globalThis.fetch(input, init),
    now: Date.now,
  });
  const client = createClient({
    baseUrl: api,
    token: auth.token,
    fetch: auth.fetch,
    onUnauthorized: () => d.onSignedOut(source.id),
  });
  const sync = new SyncEngine({
    client,
    storage: memoryStorage(),
    eventSource: null,
    pollMs: POLL_MS,
    onEvent: (e) => d.onChange(source.id, e.kind),
  });
  const files = new FileUrlCache((sha256) => client.call("file-url", { params: { sha256 } }));
  const token = d.token(source.id);
  const trustedDeviceId = token?.kind === "password" ? token.deviceId : undefined;
  return { source, signedIn: token !== null, client, sync, files, trustedDeviceId };
}
