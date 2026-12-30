// The discovered-server list: one row per server id and address, expiring
// rows not heard for 30 seconds.
import type { DiscoveredServer } from "./protocol";

/**
 * @internal Exported for its tests. A server heard longer ago than this disappears from the list: three of its
 * announces, so a lost packet or two never drops a server that is still there.
 */
export const ANNOUNCE_TTL_MS = 30_000;

interface SeenServer {
  server: DiscoveredServer;
  seenAt: number;
}

/** @internal Exported for its tests. The most rows the list holds; a later server takes the place of the one unheard longest. */
export const MAX_SERVERS = 20;

const rowKey = (server: DiscoveredServer) => `${server.serverId}\n${server.url}`;

const sameRow = (a: DiscoveredServer, b: DiscoveredServer) => a.name === b.name && a.mode === b.mode && a.version === b.version;

/**
 * Keeps the latest announce per server id and address, and drops stale ones.
 * Keying by the address too means a replayed server id can't move a listed
 * server to another address: it shows as a row of its own.
 */
export class ServerStore {
  private readonly seen = new Map<string, SeenServer>();

  /**
   * Records an announce at now, refreshing that row's lifetime. Returns
   * whether the list changed, so a server announcing again doesn't redraw it.
   */
  record(server: DiscoveredServer, now: number): boolean {
    const key = rowKey(server);
    const known = this.seen.get(key);
    if (!known && this.seen.size >= MAX_SERVERS) {
      // One device can announce any number of servers: a full list must not keep a real one out.
      const [quiet] = [...this.seen].reduce((a, b) => (b[1].seenAt < a[1].seenAt ? b : a));
      this.seen.delete(quiet);
    }
    this.seen.set(key, { server, seenAt: now });
    return !known || !sameRow(known.server, server);
  }

  /** Drops servers not seen for ANNOUNCE_TTL_MS; true when something changed. */
  prune(now: number): boolean {
    const cutoff = now - ANNOUNCE_TTL_MS;
    let removed = false;
    for (const [key, entry] of this.seen) {
      if (entry.seenAt <= cutoff) {
        this.seen.delete(key);
        removed = true;
      }
    }
    return removed;
  }

  /** The servers in first-heard order. */
  list(): DiscoveredServer[] {
    return Array.from(this.seen.values(), (entry) => entry.server);
  }

  clear(): void {
    this.seen.clear();
  }
}
