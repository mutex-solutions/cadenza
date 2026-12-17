// The discovered-server list: dedupes by server id and expires servers not
// heard for 15 seconds. Pure and clock-injected, so tests need no timers.
import type { DiscoveredServer } from "./protocol";

/** @internal Exported for its tests. A server heard longer ago than this disappears from the list. */
export const ANNOUNCE_TTL_MS = 15_000;

interface SeenServer {
  server: DiscoveredServer;
  seenAt: number;
}

/** Keeps the latest announce per server id and drops stale ones. */
export class ServerStore {
  private readonly seen = new Map<string, SeenServer>();

  /** Records an announce at now, refreshing that server's lifetime. */
  record(server: DiscoveredServer, now: number): void {
    this.seen.set(server.serverId, { server, seenAt: now });
  }

  /** Drops servers not seen for ANNOUNCE_TTL_MS; true when something changed. */
  prune(now: number): boolean {
    const cutoff = now - ANNOUNCE_TTL_MS;
    let removed = false;
    for (const [id, entry] of this.seen) {
      if (entry.seenAt <= cutoff) {
        this.seen.delete(id);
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
