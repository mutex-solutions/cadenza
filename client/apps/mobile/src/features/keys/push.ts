/** What a tapped notification about a request for a key opens. */
import { keysKnown } from "@cadenza/app-state/keys/switch";
import type { Screen } from "../../lib/nav";

/** The screen, or null when the source doesn't offer keys now: then the tap opens nothing else instead. Ask it first. */
export function screenOfKeyTap(source: { id: string; url: string }, client: object, request: string): Screen | null {
  return keysKnown(client, source.url) ? { name: "agent-keys", source: source.id, client, request } : null;
}
