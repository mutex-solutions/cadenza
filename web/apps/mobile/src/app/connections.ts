import type { Source } from "@cadenza/app-state";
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
  /** A change on the source: the library reloads it. */
  onChange: (id: string) => void;
}

/** connect builds one source's client, change feed and file links. */
export function connect(source: Source, d: ConnectDeps): SourceConn {
  const auth = sourceAuth({
    origin: source.url,
    get: () => d.token(source.id),
    save: (t) => d.saveToken(source.id, t),
    fetch: (input, init) => globalThis.fetch(input, init),
    now: Date.now,
  });
  const client = createClient({
    baseUrl: source.url,
    token: auth.token,
    fetch: auth.fetch,
    onUnauthorized: () => d.onSignedOut(source.id),
  });
  const sync = new SyncEngine({
    client,
    storage: memoryStorage(),
    eventSource: null,
    pollMs: POLL_MS,
    onEvent: () => d.onChange(source.id),
  });
  const files = new FileUrlCache((sha256) => client.call("file-url", { params: { sha256 } }));
  const token = d.token(source.id);
  const trustedDeviceId = token?.kind === "password" ? token.deviceId : undefined;
  return { source, signedIn: token !== null, client, sync, files, trustedDeviceId };
}
