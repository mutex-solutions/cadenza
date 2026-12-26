// Every question for library rows: they hold other people's artifacts too, once the server names `share`.
import type { Client } from "@cadenza/app-transport";
import type { LibraryPage, LibraryQuery } from "@cadenza/app-transport/api";
import { heardHas, serverHas } from "../serverFeatures.ts";

/** Asks at once where the server's version was heard before, as at the start of the web app; else after hearing it. */
export function askLibrary(client: Pick<Client, "call">, query: LibraryQuery): Promise<LibraryPage> {
  const ask = (originals: boolean) => client.call("library", { query: originals ? { ...query, originals } : query });
  const heard = heardHas(client, "share");
  return heard === undefined ? serverHas(client, "share").then(ask) : ask(heard);
}
