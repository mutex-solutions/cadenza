/** The links of the files a post's page shows, and when it is worth asking for one again. */
import { useEffect, useRef, type RefObject } from "react";
import { ApiError } from "@cadenza/app-transport";
import { jsCall } from "../../lib/bridge";

/** Gets the link the page asked for. missing: the files that didn't load and haven't come since. */
export async function linkFor(
  asked: { sha256: string; again?: true },
  resolveFile: (sha256: string, again?: boolean) => Promise<string>,
  missing: Set<string>,
): Promise<string> {
  try {
    const url = await (asked.again ? resolveFile(asked.sha256, true) : resolveFile(asked.sha256));
    missing.delete(asked.sha256);
    return url;
  } catch (e) {
    missing.add(asked.sha256);
    throw e;
  }
}

/** The server's status when it refused a file, for the page not to ask for that one again; none when nobody answered. */
export const statusOf = (e: unknown): number[] => (e instanceof ApiError && e.status ? [e.status] : []);

/** Tells the page when the source is out of reach, a new page too, and when it answers again. */
export function useTellAway(
  web: RefObject<{ injectJavaScript: (js: string) => void } | null>,
  { ready, loads }: { ready: boolean; loads: number },
  away: boolean,
): void {
  const told = useRef(false);
  useEffect(() => {
    if (!ready || (!away && !told.current)) return;
    told.current = away;
    web.current?.injectJavaScript(jsCall("server", away));
  }, [web, ready, loads, away]);
}
