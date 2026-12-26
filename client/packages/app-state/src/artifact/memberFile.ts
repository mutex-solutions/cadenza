// The link to a file of an artifact. A file of somebody else's artifact opens only through that artifact.
import type { Client } from "@cadenza/app-transport";
import type { FileURL } from "@cadenza/app-transport/api";

/** The signed link to a file, which downloads as name. of: somebody else's artifact that you were given and that holds it. */
export function fileLink(client: Pick<Client, "call">, sha256: string, name?: string, of?: string): Promise<FileURL> {
  const query = name ? { name } : {};
  return of ? client.call("member-file", { params: { id: of, sha256 }, query }) : client.call("file-url", { params: { sha256 }, query });
}
