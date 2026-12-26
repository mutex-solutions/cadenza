import type { Client } from "@cadenza/app-transport";
import type { SentCopy } from "@cadenza/app-transport/api";

/**
 * Finishes a copy its source never confirmed by asking for the same one again: no second copy is made. One that
 * follows new versions starts at the latest; any other keeps the version it was shared with.
 * `as` is the @name a person's copy goes out under (NameLine.go).
 */
export async function shareAgain(client: Client, c: SentCopy, as: { as?: string } = {}): Promise<void> {
  const params = { id: c.artifact_id };
  const sync = c.sync === "auto";
  const how = { sync, version: sync ? undefined : c.version };
  if (c.audience === "public") await client.call("copy-publish", { params, body: { host_id: c.host_id ?? "", ...how } });
  else await client.call("copy-send", { params, body: { to: c.to ?? "", host_id: c.host_id, ...how, ...as } });
}
