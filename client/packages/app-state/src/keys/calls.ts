/** The calls about keys for agents, for the screens of a source that offers them. No other code has them. */
import { addEndpoints, ApiError, type Client, type ParamNames } from "@cadenza/app-transport";
import { keyEndpoints, type KeyEndpointTypes } from "@cadenza/app-transport/keysApi";
import { askKeys, askKeysAgain, keysKnown, namedKeys } from "./switch.ts";

type KeyEndpointName = keyof typeof keyEndpoints;

type Params<N extends KeyEndpointName> = ParamNames<(typeof keyEndpoints)[N]["path"]>;
type Input<N extends KeyEndpointName> = KeyEndpointTypes[N]["input"];
type Options<N extends KeyEndpointName> = ([Params<N>] extends [never] ? unknown : { params: Record<Params<N>, string> }) &
  ([Input<N>] extends [void] ? unknown : { body: Input<N> });

/** Calls one endpoint about keys by name, as Client.call does for the others. */
export type KeyCall = <N extends KeyEndpointName>(
  name: N,
  ...options: unknown extends Options<N> ? [] : [Options<N>]
) => Promise<KeyEndpointTypes[N]["output"]>;

/** A browser uses its own origin; a phone can keep several sources side by side. */
export const keyServer = (client: Pick<Client, "baseUrl">): string => client.baseUrl || globalThis.location?.origin || "";

/**
 * The calls through a source's own client. Nothing is sent to a source that isn't reached over HTTPS, or that didn't name
 * keys when it was last asked: that is looked at again as the call leaves, for it may have waited. A 404 may mean that
 * they were switched off just now: the source is asked, and what is open about its keys closes (followKeys). A source that
 * named them and then gave no answer is asked again first: until it answers, nobody knows whether anything is gone.
 */
export function keyCalls(client: Pick<Client, "call" | "baseUrl">): KeyCall {
  addEndpoints(keyEndpoints);
  const send = client.call as unknown as (name: string, options?: unknown) => Promise<never>;
  return async (name, ...options) => {
    const url = keyServer(client);
    const none = new ApiError("not_found", "This server doesn't offer keys for agents.", 404);
    const last = (): undefined => {
      const offered = keysKnown(client, url);
      if (offered) return;
      throw offered === undefined && namedKeys(client)
        ? new ApiError("offline", "The Cadenza server isn't responding right now", 0, "try again in a moment", undefined, {
            neverSent: true,
          })
        : none;
    };
    if (keysKnown(client, url) === undefined) await askKeysAgain(client);
    last();
    try {
      return await send(name, { ...(options[0] as object | undefined), last });
    } catch (e) {
      if (e instanceof ApiError && e.status === 404 && e !== none) void askKeys(client);
      throw e;
    }
  };
}
