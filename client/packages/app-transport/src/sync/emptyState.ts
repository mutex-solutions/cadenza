import type { SyncState } from "./types.ts";

/** What is known before the server or the saved copy has answered. */
export const EMPTY: SyncState = {
  ready: false,
  fromCache: false,
  inbox: [],
  threads: {},
  unavailable: {},
  cursor: 0,
  connection: "connecting",
};
