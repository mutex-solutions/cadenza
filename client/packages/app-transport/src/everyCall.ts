// The client with every call. The web app's first load takes the one in client.ts, which has only the calls of the first
// screen, and adds the others with its first later file (bundle budget).
import { laterEndpoints } from "./api.later.gen.ts";
import { addEndpoints, createClient as startClient, type Client, type ClientOptions } from "./client.ts";
import { exactJson } from "./exactNumbers.ts";

export function createClient(opts: ClientOptions = {}): Client {
  addEndpoints(laterEndpoints, exactJson);
  return startClient(opts);
}
