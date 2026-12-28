/**
 * What the rows of a source's settings say beside their names: the account, the level, how many devices, where it
 * publishes and what it stores. Kept while the app runs, so Back shows them at once; a source that doesn't answer leaves
 * its rows without a value.
 */
import { useEffect, useSyncExternalStore } from "react";
import { AppState } from "react-native";
import { accountUsage, askVersion, capabilitiesOf, type UsageView } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { ShareHost } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";

const W = S.phoneSettings;

export interface ServerFacts {
  email?: string;
  /** A new address waits for its emailed link. */
  emailWaits?: boolean;
  /** The access level, 1 to 4. */
  level?: number;
  devices?: number;
  /** Phones and browsers waiting for approval; a Local source lists them. */
  waiting?: number;
  /** The names of the servers it publishes to. */
  hosts?: string[];
  /** One of them disconnected it. */
  hostLost?: boolean;
  /** Stored files, "1.2 GB". */
  used?: string;
  /** A limit is nearly or wholly used up, in words. */
  full?: string;
}

const NONE: ServerFacts = {};
const kept = new WeakMap<object, ServerFacts>();
const listeners = new Set<() => void>();
const subscribe = (tell: () => void) => {
  listeners.add(tell);
  return () => void listeners.delete(tell);
};

/** A page read or changed something the rows say. */
export function knowFacts(client: object, facts: ServerFacts): void {
  kept.set(client, { ...kept.get(client), ...facts });
  listeners.forEach((tell) => tell());
}

/** What the row Server says of the usage. */
export const usedFacts = (u: UsageView): ServerFacts => ({
  used: u.used,
  full: u.rows.some((r) => (r.percent ?? 0) >= 100) ? W.full : u.near.artifacts || u.near.bytes ? W.almostFull : undefined,
});

/** The first thing wrong with a source, in the words and the order of its own rows. */
export const troubleOf = (f: ServerFacts): string | undefined => (f.waiting ? W.waiting(f.waiting) : f.hostLost ? W.disconnected : f.full);

export const hostFacts = (hosts: readonly ShareHost[]): ServerFacts => ({
  hosts: hosts.map((h) => h.name),
  hostLost: hosts.some((h) => h.disconnected),
});

type Ask = Pick<Client, "call">;

const readLevel = async (client: Ask) => ({ level: (await client.call("access")).level });

const readings: ((client: Client) => Promise<ServerFacts>)[] = [
  readLevel,
  async (client) => {
    const me = await client.call("me");
    return { email: me.email, emailWaits: !!me.pending_email };
  },
  async (client) => {
    const local = capabilitiesOf(await askVersion(client)).mode === "local";
    const [people, clis] = await Promise.all([client.call(local ? "trusted-devices" : "signin-devices"), client.call("machines")]);
    return { devices: people.devices.length + clis.machines.length };
  },
  async (client) => {
    if (capabilitiesOf(await askVersion(client)).mode !== "local") return {};
    return { waiting: (await client.call("trusted-device-requests")).requests.length };
  },
  async (client) => hostFacts((await client.call("share-hosts")).hosts),
  async (client) => usedFacts(accountUsage(await client.call("usage"))),
];

function useAsked(clients: readonly Client[], ask: (client: Client) => void) {
  useEffect(() => {
    const now = () => clients.forEach(ask);
    now();
    const sub = AppState.addEventListener("change", (state) => state === "active" && now());
    return () => sub.remove();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the clients, not the list that holds them
  }, clients);
}

const factsOf = (client: object | undefined) => (client && kept.get(client)) ?? NONE;

/** The facts of one source, asked again each time the app comes back. */
export function useServerFacts(client: Client | undefined): ServerFacts {
  useAsked(client ? [client] : [], (c) => {
    for (const read of readings) void read(c).then((facts) => knowFacts(c, facts), ignore);
  });
  return useSyncExternalStore(subscribe, () => factsOf(client));
}

const ignore = () => undefined;

/** The access level of each source; undefined for one that hasn't said. */
export function useLevels(clients: readonly Client[]): (number | undefined)[] {
  useAsked(clients, (c) => void readLevel(c).then((facts) => knowFacts(c, facts), ignore));
  const said = useSyncExternalStore(subscribe, () => clients.map((c) => factsOf(c).level ?? "").join());
  return said.split(",").map((level) => (level ? Number(level) : undefined));
}
