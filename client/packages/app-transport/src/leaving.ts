// What a request asks just before it leaves: whether the server answers, and what is chosen at the last moment.
import { discard } from "./discard.ts";

export const isAbort = (err: unknown) => err instanceof DOMException && err.name === "AbortError";

/** Whether the server answers at all; version is the address of the call that asks nothing of it. */
export async function answers(
  { fetch, signal }: { fetch: (input: string, init?: RequestInit) => Promise<Response>; signal?: AbortSignal },
  version: string,
  credentials: RequestCredentials,
): Promise<boolean> {
  try {
    discard(await fetch(version, { signal, credentials }));
    return true;
  } catch (err) {
    if (isAbort(err)) throw err;
    return false;
  }
}

/** What is chosen as a request leaves. Its no is told as it is, and not taken for a lost connection. */
export function lastWord(last?: () => RequestInit) {
  let stopped: { why: unknown } | undefined;
  const say = () => {
    try {
      return last?.() ?? {};
    } catch (why) {
      stopped = { why };
      throw why;
    }
  };
  return {
    say: last && say,
    rethrow: () => {
      if (stopped) throw stopped.why;
    },
  };
}
