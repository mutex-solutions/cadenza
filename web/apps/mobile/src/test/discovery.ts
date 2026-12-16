// Fakes and fixtures for the LAN discovery tests: one wire announce and one
// parsed server, overridable field by field.
import type { DiscoveredServer } from "../lib/discovery/protocol";

/** A valid announce object; pass overrides to break or change fields. */
export function wire(over: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    cadenza: 1,
    type: "announce",
    server_id: "home",
    name: "Home server",
    mode: "local",
    url: "http://192.168.1.5:7380",
    version: "0.2.4",
    ...over,
  };
}

/** The DiscoveredServer that wire() parses into; pass overrides to change fields. */
export function server(over: Partial<DiscoveredServer> = {}): DiscoveredServer {
  return {
    serverId: "home",
    name: "Home server",
    mode: "local",
    url: "http://192.168.1.5:7380",
    version: "0.2.4",
    ...over,
  };
}
