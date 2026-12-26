// The last answer about share requests, kept for when you come back to the library, whose rows wait for the first one.
import { ApiError, type Client } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";

/** What the server last said about share requests; an error keeps the requests known before it. */
export interface Requests {
  items: SharedItem[];
  error: unknown;
}

/** Whether there is something to show. That the server is away, the library itself says. */
export const showsRequests = ({ items, error }: Requests): boolean =>
  items.length > 0 || (!!error && !(error instanceof ApiError && error.offline));

const WAIT_MS = 3000;

const last = new WeakMap<Client, Requests>();
/** When the wait of each client is over, whatever is opened or searched meanwhile. */
const ends = new WeakMap<Client, number>();

/** When the rows stop waiting for the first answer: at most 3 s after this was first asked, whatever is opened meanwhile. */
export function waitEnds(client: Client): number {
  const end = ends.get(client) ?? Date.now() + WAIT_MS;
  ends.set(client, end);
  return end;
}

export const lastRequests = (client: Client): Requests | undefined => last.get(client);

export function keepRequests(client: Client, requests: Requests): void {
  last.set(client, requests);
}

/** Someone else signs in: what the last person was sent is not theirs. */
export function forgetRequests(client: Client): void {
  last.delete(client);
  ends.delete(client);
}
