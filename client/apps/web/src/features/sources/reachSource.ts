/** What an address answered: why it can't be added, or the Cadenza server's mode ("local", "public"). */
export type Reached = { error: string } | { mode: string };

/** Asks an address whether a Cadenza server answers there, before the tab leaves for its sign-in. */
export async function reachSource(fetch: typeof globalThis.fetch, url: string): Promise<Reached> {
  const host = new URL(url).host;
  let res: Response;
  try {
    res = await fetch(`${url}/api/v1/version`, { redirect: "error" });
  } catch {
    return { error: `Can't reach ${host}. Check the address and that the server is running.` };
  }
  const v = (await res.json().catch(() => null)) as { api?: unknown; mode?: unknown } | null;
  if (!res.ok || typeof v?.api !== "number") return { error: `${host} isn't a Cadenza server.` };
  return { mode: typeof v.mode === "string" ? v.mode : "" };
}
