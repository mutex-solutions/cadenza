import type { EndpointName } from "../api.gen.ts";
import type { Client } from "../client.ts";

/** What was asked for before the server was heard; undefined once it was. */
export interface AskedReads {
  asked?: [EndpointName, Promise<unknown>][];
}

/** A client that notes what is asked for. In the web app's first load, so what is done with it is in unansweredReads.ts. */
export function noting(client: Client, reads: AskedReads): Client {
  const call: Client["call"] = (name, ...args) => {
    const answer = client.call(name, ...args);
    reads.asked?.push([name, answer]);
    return answer;
  };
  return { ...client, call };
}
