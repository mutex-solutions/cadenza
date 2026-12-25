// The library's rows wait a moment for the share requests above them, and the last answer is kept for when you come back.
import { useCallback, useEffect, useState } from "react";
import type { Client } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";

/** What the server last said about share requests; an error keeps the requests known before it. */
export interface Requests {
  items: SharedItem[];
  error: unknown;
}

const WAIT_MS = 3000;

const last = new WeakMap<Client, Requests>();
/** When the wait of each client is over, whatever is opened or searched meanwhile. */
const ends = new WeakMap<Client, number>();

export const lastRequests = (client: Client): Requests | undefined => last.get(client);

export function keepRequests(client: Client, requests: Requests): void {
  last.set(client, requests);
}

/** Someone else signs in: what the last person was sent is not theirs. */
export function forgetRequests(client: Client): void {
  last.delete(client);
  ends.delete(client);
}

/** Whether the rows still wait for the first answer: at most 3 s, once. `on`: the requests show above them. */
export function useRequestsWait(client: Client, on: boolean): [waiting: boolean, answered: () => void] {
  const [over, setOver] = useState(false);
  const waiting = on && !over && !last.has(client) && Date.now() < (ends.get(client) ?? Infinity);
  useEffect(() => {
    if (!waiting) return;
    const end = ends.get(client) ?? Date.now() + WAIT_MS;
    ends.set(client, end);
    const timer = setTimeout(() => setOver(true), end - Date.now());
    return () => clearTimeout(timer);
  }, [client, waiting]);
  return [waiting, useCallback(() => setOver(true), [])];
}
