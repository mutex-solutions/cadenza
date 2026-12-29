import { fileLink } from "@cadenza/app-state";
import { type Client, leftOf, steadyNow } from "@cadenza/app-transport";

/**
 * resolveFile for the viewer: asks the server for a signed link and reuses it
 * until shortly before it expires. The link downloads as name, what the post
 * calls the file. of: somebody else's artifact that holds it.
 */
export function fileResolver(
  client: Client,
  now: () => number = steadyNow,
): (sha256: string, name?: string, of?: string) => Promise<string> {
  const cache = new Map<string, { url: string; end: number }>();
  const pending = new Map<string, Promise<string>>();
  return (sha256, name, of) => {
    const key = `${of ?? ""}/${sha256}/${name ?? ""}`;
    const hit = cache.get(key);
    if (hit && hit.end - 30_000 > now()) return Promise.resolve(hit.url);
    const p = pending.get(key);
    if (p) return p;
    const req = fileLink(client, sha256, name, of)
      .then((r) => {
        cache.set(key, { url: r.url, end: now() + leftOf(r, client.baseUrl) });
        return r.url;
      })
      .finally(() => pending.delete(key));
    pending.set(key, req);
    return req;
  };
}
