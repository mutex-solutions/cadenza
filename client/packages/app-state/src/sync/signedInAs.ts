import type { Client } from "@cadenza/app-transport";
import { accountName } from "../accounts/accounts.ts";

/** Who is signed in at a server, as it shows them to others: "" when it can't be reached or doesn't say. */
export async function signedInAs(client: Client): Promise<string> {
  try {
    // A server from before @names knows only the account.
    const [me, shown] = await Promise.all([client.call("me"), client.call("people").catch(() => undefined)]);
    return shown?.name || (shown?.handle ? `@${shown.handle}` : accountName({ ...me, id: "" }));
  } catch {
    return "";
  }
}
