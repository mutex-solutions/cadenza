import type { Client } from "@cadenza/app-transport";
import type { SentCopy } from "@cadenza/app-transport/api";

/**
 * Finishes a copy its source never confirmed by asking for the same one again: no second copy is made. One that
 * follows new versions starts at the latest; any other keeps the version it was shared with.
 */
export async function shareAgain(client: Client, c: SentCopy): Promise<void> {
  const params = { id: c.artifact_id };
  const sync = c.sync === "auto";
  const how = { sync, version: sync ? undefined : c.version };
  // The server finds the page by its name; one that would end must not come out open for good.
  const page = { host_id: c.host_id ?? "", name: c.name || undefined, ends_at: c.ends_at || undefined };
  if (c.audience === "public") await client.call("copy-publish", { params, body: { ...page, ...how } });
  else await client.call("copy-send", { params, body: { to: c.to ?? "", host_id: c.host_id, ...how } });
}
