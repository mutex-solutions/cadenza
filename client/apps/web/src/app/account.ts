// Whose things this browser keeps. What was opened here outlasts a sign-out; unsent words go with it, and outlast only a
// sign-in that ran out. When someone else signs in, everything is forgotten before anything is shown.
import { ACCOUNT_KEY, read, write } from "./kept.ts";
import type { Services } from "./services.tsx";

/** What named it before ACCOUNT_KEY existed: the owner of the list of sources. */
const EARLIER_KEY = "cadenza.source-account";

/** Who came in last in this page: known also when the browser keeps nothing, or its storage was cleared. */
const cameIn = new WeakMap<object, string>();

/**
 * Makes account the one this browser's things belong to. Call it before showing anything: a failure to forget the
 * last person rejects, and leaves them named so the next try forgets them.
 */
export async function enterAccount(services: Services, account: string): Promise<void> {
  const before = read(ACCOUNT_KEY) ?? read(EARLIER_KEY) ?? cameIn.get(services.client);
  if (before && before !== account) await (await import("./forgetAccount.ts")).forgetAccount(services);
  cameIn.set(services.client, account);
  write(ACCOUNT_KEY, account);
  services.sources.setAccount(account);
}
