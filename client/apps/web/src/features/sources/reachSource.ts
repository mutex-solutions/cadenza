/** Asks an address whether a Cadenza server answers there, before the tab leaves for its sign-in. */
export async function reachSource(fetch: typeof globalThis.fetch, url: string): Promise<string | undefined> {
  const host = new URL(url).host;
  let res: Response;
  try {
    res = await fetch(`${url}/api/v1/version`, { redirect: "error" });
  } catch {
    return `Can't reach ${host}. Check the address and that the server is running.`;
  }
  const v = (await res.json().catch(() => null)) as { api?: unknown } | null;
  if (!res.ok || typeof v?.api !== "number") return `${host} isn't a Cadenza server.`;
}
