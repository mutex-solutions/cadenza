// Whose things this browser keeps. What was opened here outlasts a sign-out; unsent words go with it, and outlast only a
// sign-in that ran out. When someone else signs in, everything is forgotten before anything is shown. Another server at
// this address has its own accounts, also when one is called the same: the list and unsent
// words stay, without sign-ins, only for who is surely the same person (forgetAccount.ts).
import { ACCOUNT_KEY, cameIn, PERSON_KEY, plainAddress, read, write, type Person } from "./kept.ts";
import type { Services } from "./services.tsx";
import { HOME, isAnother, noteServer, SERVERS } from "./unsentWords.ts";

/** What named it before ACCOUNT_KEY existed: the owner of the list of sources. */
const EARLIER_KEY = "cadenza.source-account";

/**
 * Makes account the one this browser's things belong to. Call it before showing anything: a failure to forget the
 * last person rejects, and leaves them named so the next try forgets them. server is the server's own id, if it says one.
 * person: what tells whether it is surely the one before, should another server be there.
 */
export async function enterAccount(services: Services, account: string, server?: string, person: Person = {}): Promise<void> {
  const named = read(ACCOUNT_KEY);
  const before = named ?? read(EARLIER_KEY) ?? cameIn.get(services.client);
  const other = !!before && before !== account;
  if (other || isAnother(HOME, server)) {
    const { forgetAccount } = await import("./forgetAccount.ts");
    // Another tab can have let them in while it loaded: what is kept is theirs then, and this page starts over (signedOut.ts).
    if (isAnother(HOME, server)) await forgetAccount(services, { account, person });
    else if (other && (!named || read(ACCOUNT_KEY) !== account)) await forgetAccount(services);
  }
  // A tab of a version that knows no server ids starts over only when the account changes, if for a moment.
  if (isAnother(HOME, server)) write(ACCOUNT_KEY, null);
  noteServer(HOME, server);
  cameIn.set(services.client, account);
  write(ACCOUNT_KEY, account);
  write(PERSON_KEY, JSON.stringify([account, read(SERVERS + HOME), person.mode, plainAddress(person.email)]));
  services.sources.setAccount(account);
}
