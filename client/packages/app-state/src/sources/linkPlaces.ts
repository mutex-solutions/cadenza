// Which links of a source are its own. A server says where its files and pages are (Version.links_at), and then nothing
// it links to is opened or fetched anywhere else. One from before it said so is judged by the link alone.
import { fileLinkOk, PlainError, type Client } from "@cadenza/app-transport";
import type { LinkPlaces } from "@cadenza/app-transport/api";
import { webAddress } from "../links/webAddress.ts";
import { askVersion, lastPlaces } from "../serverFeatures.ts";

type Asked = Pick<Client, "call" | "baseUrl">;

function originOf(link: string): string | undefined {
  try {
    return new URL(link).origin;
  } catch {
    return undefined;
  }
}

/** Whether a server names the place link points to. The list is what the server sent: it may be anything. */
function names(places: LinkPlaces, kind: keyof LinkPlaces, link: string): boolean {
  const list: unknown = places[kind];
  const at = originOf(link);
  return Array.isArray(list) && !!at && list.some((p) => typeof p === "string" && originOf(p) === at);
}

/**
 * Whether the server behind client can keep a file at link: "named" when it is there or says so, "likely" when it is too
 * old to say and nothing speaks against it. from: its address, when the client has none. own: the server a copy goes to.
 */
export async function fileFrom(
  client: Asked,
  link: string,
  { from = client.baseUrl, own }: { from?: string; own?: string } = {},
): Promise<"named" | "likely" | false> {
  // This app's own server, at the address the page is from.
  if (!from) return /^https?:\/\/[^/?#\\@]+([/?#]|$)/i.test(link) && "named";
  if (!fileLinkOk(link, from, own)) return false;
  if (originOf(link) === originOf(from)) return "named";
  const last = lastPlaces(client);
  if (last && names(last, "files", link)) return "named";
  // Asked before it is refused: the server may keep its files somewhere else since.
  const now =
    last === null
      ? null
      : await askVersion(client).then(
          (v) => v.links_at ?? null,
          () => last ?? null,
        );
  return now === null ? "likely" : names(now, "files", link) && "named";
}

/** The link to a file the server gave, if it is one of its own (fileFrom). */
export async function ownFileLink(client: Asked, link: string): Promise<string> {
  if (await fileFrom(client, link)) return link;
  throw new PlainError("Couldn't get the file. Try again.");
}

/** Whether link can be a page of the server behind client, by what it last said (whenPages tells when that may change). */
export function pageFrom(client: Pick<Client, "baseUrl">, link: string): boolean {
  if (!client.baseUrl || originOf(link) === originOf(client.baseUrl)) return true;
  const places = lastPlaces(client);
  return !places || names(places, "pages", link);
}

/** The page where a source's owner confirms a connection, when link can be one: its server has checked whose it is. */
export function confirmPage(link: unknown): string | undefined {
  const page = webAddress(link);
  try {
    const u = new URL(page);
    return !u.username && !u.password && u.pathname.endsWith("/connect") ? page : undefined;
  } catch {
    return undefined;
  }
}
