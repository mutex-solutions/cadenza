/** What each screen about keys is given, the same on the web and on the phone. */
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import type { KeyTools } from "./types.ts";

/** Opens the list of computers at this one. */
interface ToComputer {
  onOpenComputer: (machine: string) => void;
}

/** machine: only this computer, when a request led here. */
export interface ComputerSlot extends KeyTools {
  machine?: string;
}

/**
 * The one request a card or a receipt is about. reload: read it again, as after an answer; it may then be the other's.
 * show: it was read or answered just now, and is this one.
 */
export interface RequestSlot extends KeyTools, ToComputer {
  row: KeyRequestRow;
  reload: () => void;
  show: (row: KeyRequestRow) => void;
}

export interface HistorySlot extends KeyTools, ToComputer {
  onOpenRequest: (id: string) => void;
}

/** Where one is in Keys for agents: a list, at one computer, or at one request, which stands in the place of the lists. */
export interface KeyPlace {
  view: "computers" | "history";
  machine?: string;
  request?: string;
}
