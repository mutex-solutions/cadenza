// Which pages are a source's own. Apart from linkPlaces.ts: the web app needs this from its start, the way to files later.
import type { Client } from "@cadenza/app-transport";
import type { LinkPlaces } from "@cadenza/app-transport/api";
import { lastPlaces } from "../serverFeatures.ts";

export function originOf(link: string): string | undefined {
  try {
    return new URL(link).origin;
  } catch {
    return undefined;
  }
}

/** Whether a server names the place link points to. The list is what the server sent: it may be anything. */
export function names(places: LinkPlaces, kind: keyof LinkPlaces, link: string): boolean {
  const list: unknown = places[kind];
  const at = originOf(link);
  return Array.isArray(list) && !!at && list.some((p) => typeof p === "string" && originOf(p) === at);
}

/** Whether link can be a page of the server behind client, by what it last said (whenPages tells when that may change). */
export function pageFrom(client: Pick<Client, "baseUrl">, link: string): boolean {
  if (!client.baseUrl || originOf(link) === originOf(client.baseUrl)) return true;
  const places = lastPlaces(client);
  return !places || names(places, "pages", link);
}
