import type { RequestSlot as SharedRequestSlot } from "@cadenza/key-card";
import type { KeyPhone } from "./phone";

export type { ComputerSlot, HistorySlot } from "@cadenza/key-card";

/** As on the web, and the phone itself: a card asks it for an unlock and to hide the screen. */
export interface RequestSlot extends SharedRequestSlot {
  phone: KeyPhone;
}
