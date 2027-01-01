// What this phone keeps of settings sync beside the choice itself.
import type { JoinMode, Source, Stamps, SyncCategory, Values } from "@cadenza/app-state";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "../native/secureStore";

type People = Record<string, Pick<Kept, "account" | "server">>;

export interface Kept {
  appearance?: Stamps;
  /** The first-time answer, for each category that hasn't synced with it yet. */
  joins?: Partial<Record<SyncCategory, JoinMode>>;
  sources?: Stamps;
  notifications?: Stamps;
  /** The notification choices the last sync saw. */
  seen?: Values;
  notes?: Stamps;
  /** The choices about notes the last sync saw. */
  notesSeen?: Values;
  /** The account these were synced with. */
  account?: string;
  /** The id of the server that account is on: every home server calls its owner the same. */
  server?: string;
  /** The account that synced through each source last, by the source's id: anybody else there is asked first. */
  people?: People;
  /** The id of the source where sync went off by itself, until the switch is used again. */
  stoppedAt?: string;
}

export const save = (k: Kept) => secureStore.setItemAsync(STORE_KEYS.settingsSyncStamps, JSON.stringify(k)).catch(() => undefined);

/** Who synced through each source last. An older version of the app kept only the one of the source chosen, through. */
export function peopleOf({ people, account, server }: Kept, list: Source[] | undefined, through: string): People {
  const id = list?.find((s) => s.url === through)?.id;
  return people ?? (id && account ? { [id]: { account, server } } : {});
}

/** Whether the account at a source isn't the one of last time; an older server doesn't say its id. */
export function isSomebodyElse(was: People[string] | undefined, me: { owner_id: string; server_id?: string }): boolean {
  return !!was?.account && (was.account !== me.owner_id || (!!was.server && !!me.server_id && was.server !== me.server_id));
}
