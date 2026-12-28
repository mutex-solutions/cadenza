// Every question for library rows: they hold other people's artifacts too, once the server names `share`.
import type { Client } from "@cadenza/app-transport";
import type { LibraryPage, LibraryQuery } from "@cadenza/app-transport/api";
import { heardHas, serverHas } from "../serverFeatures.ts";

/** The server is older than the filter: it would leave one agent out and show everything, or refuse Only you. */
export class OlderServer extends Error {}

/** Whether only a server that names its agents knows this filter. */
const isNewer = (q: LibraryQuery): boolean => !!q.agent || !!q.also?.split(",").includes("only_you");

/** Whether the server's last counts named its agents, by its client. */
const names = new WeakMap<object, boolean>();

type Asks = Pick<Client, "call">;

async function ask(client: Asks, query: LibraryQuery): Promise<LibraryPage> {
  // Asks at once where the server's version was heard before, as at the start of the web app; else after hearing it.
  const originals = heardHas(client, "share") ?? (await serverHas(client, "share"));
  const page = await client.call("library", { query: originals ? { ...query, originals } : query });
  if (page.counts) names.set(client, !!page.counts.agents);
  return page;
}

/** Throws OlderServer instead of asking a server for a filter it doesn't know. */
export async function askLibrary(client: Asks, query: LibraryQuery): Promise<LibraryPage> {
  if (!isNewer(query)) return ask(client, query);
  // A no is asked again: the server may have been updated.
  if (!names.get(client)) await ask(client, { limit: 1 });
  if (!names.get(client)) throw new OlderServer();
  const page = await ask(client, query);
  if (!names.get(client)) throw new OlderServer();
  return page;
}
