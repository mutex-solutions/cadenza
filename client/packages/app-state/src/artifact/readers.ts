import type { Client } from "@cadenza/app-transport";

/**
 * How many agent sessions can read a canvas once it's published: the server counts them by its own access rules.
 * undefined when it can't say, as on an older server or offline.
 */
export async function canvasReaders(client: Pick<Client, "call">, artifactId?: string): Promise<number | undefined> {
  try {
    if (artifactId) return (await client.call("artifact-access", { params: { id: artifactId } })).readers;
    return (await client.call("access")).new_readers;
  } catch {
    return undefined;
  }
}
