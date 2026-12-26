/** After a sign-in: whether the source has a new @name to show this person. The sign-in never waits for it, and no answer means no. */
import { createClient, type Client } from "@cadenza/app-transport";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import type { SourceToken } from "../lib/sourceStore";

export interface NameToAsk {
  people: PeopleSettings;
  /** The owner of the server is told who will see the name in other words. */
  owner: boolean;
}

/**
 * The library is on screen by then: a name that comes later would push itself in front of something the person does.
 * @internal Exported for its tests.
 */
export const NAME_WAIT_MS = 3000;

async function ask(client: Pick<Client, "call">, toOpen: boolean): Promise<NameToAsk | null> {
  const people = await client.call("people");
  // Only a new account on a server that knows @names is asked. Local and older servers say nothing of it.
  if (!people.people_field || !people.ask_handle || people.handle) return null;
  if (toOpen) {
    // They came for something a link names: the first share asks, inside itself.
    await client.call("people-set", { body: { handle_seen: true } });
    return null;
  }
  const role = await client.call("me").then(
    (me) => me.role,
    () => "",
  );
  return { people, owner: role === "owner" };
}

export function nameToAsk(url: string, token: SourceToken, toOpen: boolean): Promise<NameToAsk | null> {
  const client = createClient({ baseUrl: url, token: () => (token.kind === "app" ? token.access : token.token) });
  return ask(client, toOpen).catch(() => null);
}

/** The answer, or null when it isn't there in time. */
export async function inTime(asked: Promise<NameToAsk | null>): Promise<NameToAsk | null> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const tooLate = new Promise<null>((resolve) => (timer = setTimeout(() => resolve(null), NAME_WAIT_MS)));
  const name = await Promise.race([asked, tooLate]);
  clearTimeout(timer);
  return name;
}
