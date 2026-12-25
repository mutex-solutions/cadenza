import { withTimeLimit } from "@cadenza/app-transport";

/** How long an address has to answer. */
const REACH_LIMIT_MS = 30_000;

/** What an address answered: why it can't be added, or the Cadenza server's mode ("local", "public"). */
export type Reached = { error: string } | { mode: string };

/** Asks an address whether a Cadenza server answers there, before the tab leaves for its sign-in. */
export async function reachSource(fetch: typeof globalThis.fetch, url: string): Promise<Reached> {
  const host = new URL(url).host;
  let ok: boolean;
  let text: string;
  try {
    [ok, text] = await withTimeLimit(REACH_LIMIT_MS, async (signal) => {
      const res = await fetch(`${url}/api/v1/version`, { redirect: "error", signal });
      return [res.ok, await res.text()] as const;
    });
  } catch {
    return { error: `Can't reach ${host}. Check the address and that the server is running.` };
  }
  type Version = { api?: unknown; mode?: unknown } | null;
  let v = null as Version;
  try {
    v = JSON.parse(text) as Version;
  } catch {
    // some other web page
  }
  if (!ok || typeof v?.api !== "number") return { error: `${host} isn't a Cadenza server.` };
  return { mode: typeof v.mode === "string" ? v.mode : "" };
}
