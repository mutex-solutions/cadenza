/** The calls about keys for agents, for the screens of a source that offers them. No other code has them. */
import { addEndpoints, ApiError, type Client, type ParamNames } from "@cadenza/app-transport";
import { keyEndpoints, type KeyEndpointName, type KeyEndpointTypes, type KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { askKeys, keysKnown } from "./switch.ts";

type Params<N extends KeyEndpointName> = ParamNames<(typeof keyEndpoints)[N]["path"]>;
type Input<N extends KeyEndpointName> = KeyEndpointTypes[N]["input"];
type Options<N extends KeyEndpointName> = ([Params<N>] extends [never] ? unknown : { params: Record<Params<N>, string> }) &
  ([Input<N>] extends [void] ? unknown : { body: Input<N> });

/** Calls one endpoint about keys by name, as Client.call does for the others. */
export type KeyCall = <N extends KeyEndpointName>(
  name: N,
  ...options: unknown extends Options<N> ? [] : [Options<N>]
) => Promise<KeyEndpointTypes[N]["output"]>;

/**
 * The calls through a source's own client. Nothing is sent to a source that isn't reached over HTTPS, or that didn't name
 * keys when it was last asked: that is looked at again as the call leaves, for it may have waited. A 404 may mean that
 * they were switched off just now: the source is asked, and what is open about its keys closes (followKeys).
 */
export function keyCalls(client: Pick<Client, "call" | "baseUrl">): KeyCall {
  addEndpoints(keyEndpoints);
  const send = client.call as unknown as (name: string, options?: unknown) => Promise<never>;
  return async (name, ...options) => {
    // The web app has no address for the server its page came from.
    const url = client.baseUrl || globalThis.location?.origin || "";
    const none = new ApiError("not_found", "This server doesn't offer keys for agents.", 404);
    const last = (): undefined => {
      if (!keysKnown(client, url)) throw none;
    };
    last();
    try {
      return await send(name, { ...(options[0] as object | undefined), last });
    } catch (e) {
      if (e instanceof ApiError && e.status === 404 && e !== none) void askKeys(client);
      throw e;
    }
  };
}

/** What a screen has of the request it asked for: the last row, or why the first reading failed. */
export interface ReadRequest {
  id?: string;
  row?: KeyRequestRow;
  error?: unknown;
}

/**
 * Reads one request for a screen. One that isn't there (any more) shows nothing, whatever the source says of keys. After
 * another failure what was read before stays: the source closes all of it when it has no keys any more. Returns how to
 * drop a late answer.
 */
export function readKeyRequest(
  client: Pick<Client, "call" | "baseUrl">,
  id: string,
  change: (next: (before: ReadRequest) => ReadRequest) => void,
): () => void {
  let live = true;
  keyCalls(client)("key-request", { params: { id } }).then(
    (row) => live && change(() => ({ id, row })),
    (error: unknown) => {
      const gone = error instanceof ApiError && error.status === 404;
      if (live) change((before) => (gone ? { id } : before.row?.id === id ? before : { id, error }));
    },
  );
  return () => {
    live = false;
  };
}
