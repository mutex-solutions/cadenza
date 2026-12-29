// Sign-outs the server never heard of: a sign-out or a removed source while the server was out of reach leaves the
// sign-in valid there. The token that ends it is kept in the secure store and used as soon as the server answers.
import { ApiError, createClient } from "@cadenza/app-transport";
import { sourceAuth } from "./sourceAuth";
import type { OwedSignOut, SourceStore, SourceToken } from "./sourceStore";

const DAY_MS = 24 * 60 * 60 * 1000;

/** How long a sign-in lasts at most on its server, so nothing is owed after it: a year for a phone approved in Local mode. */
const owedFor = (t: SourceToken) => (t.kind === "password" && t.deviceId ? 365 : 30) * DAY_MS;

type Owing = Pick<SourceStore, "changeOwedSignOuts">;

/** True when a call got no answer that settles it: no network, the server failed, or it said to try again later. */
export function unreached(e: unknown): boolean {
  return !(e instanceof ApiError) || e.status === 0 || e.status === 429 || e.status >= 500;
}

/** Notes that the sign-in with token at url still has to be ended. */
export function oweSignOut(store: Owing, url: string, token: SourceToken, now: number): Promise<void> {
  return store.changeOwedSignOuts((list) => [...list, { url, token, since: now }]);
}

/** Ends one sign-in on its server. Its token may have been refreshed on the way, so the newest comes back. */
async function endSignIn(o: OwedSignOut, d: { fetch: typeof fetch; now: () => number }): Promise<{ ended: boolean; token: SourceToken }> {
  let token = o.token;
  const auth = sourceAuth({
    origin: o.url,
    get: () => token,
    save: async (t) => {
      token = t;
    },
    fetch: d.fetch,
    now: d.now,
  });
  try {
    await createClient({ baseUrl: o.url, token: auth.token, fetch: auth.fetch }).call("logout");
    return { ended: true, token };
  } catch (e) {
    // An answer such as 401 means the sign-in is over already.
    return { ended: !unreached(e), token };
  }
}

/** Ends every owed sign-in whose server answers now; the others wait for the next try, as long as the sign-in can last. */
export async function endOwedSignOuts(
  store: Owing & Pick<SourceStore, "owedSignOuts">,
  d: { fetch: typeof fetch; now: () => number },
): Promise<void> {
  const tried = new Map<OwedSignOut, { ended: boolean; token: SourceToken }>();
  for (const o of await store.owedSignOuts()) {
    tried.set(o, d.now() - o.since > owedFor(o.token) ? { ended: true, token: o.token } : await endSignIn(o, d));
  }
  if (tried.size === 0) return;
  // Each by all it says: two may be owed since the same moment. One owed since the list was read is kept as it is.
  const results = new Map([...tried].map(([o, was]) => [JSON.stringify(o), was]));
  await store.changeOwedSignOuts((list) =>
    list.flatMap((o) => {
      const was = results.get(JSON.stringify(o));
      if (!was) return [o];
      return was.ended ? [] : [{ ...o, token: was.token }];
    }),
  );
}

/** Ends a sign-in that another one took the place of. Out of reach, the sign-out is owed. */
export async function endReplaced(
  store: Owing & Pick<SourceStore, "owedSignOuts">,
  url: string,
  was: SourceToken,
  d: { fetch: typeof fetch; now: () => number },
): Promise<void> {
  // Kept first: the phone has this token nowhere else any more.
  await oweSignOut(store, url, was, d.now());
  await endOwedSignOuts(store, d);
}
