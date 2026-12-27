/** What the screens about keys for agents are handed: how a request is checked, and what this device remembers. */
import type { Admin } from "@cadenza/app-transport/keysApi";

/** A request as the computer's helper signed it. */
export interface KeyRequest {
  v: 1;
  kind: "key";
  id: string;
  server: string;
  account: string;
  machine: string;
  helper: string;
  profile: string;
  address: string;
  methods: string[];
  fields: { name: string; label: string }[];
  asked: number;
  deadline: number;
  admin: Admin;
  suite: string;
  key: Uint8Array;
  saysAgent: string;
  saysTask: string;
  saysWhy: string;
}

/** Where a helper belongs. */
export interface Context {
  server: string;
  account: string;
  machine: string;
}

/** Who a helper says it is. */
export interface KeyPair extends Context {
  user: string;
  helper: string;
  os: string;
  public: Uint8Array;
  at: number;
}

/** What this device keeps of a computer whose words the person compared. */
export interface Pin {
  pub: Uint8Array;
  server: string;
  name: string;
  user: string;
  /** The strongest warning this device saw for it. */
  warn: Admin;
}

/** account: this device's own sign-in. machine: the row it opened. */
export interface Row {
  account: string;
  machine: string;
}

/** id: the row's own. The server's address comes from the pin. */
export interface Expected extends Row {
  id: string;
}

export type Why = "update" | "not-paired" | "changed" | "signature" | "malformed" | "late";

/** A late request passed every other check, so a receipt may show it; nothing is sent for it. */
export type Checked =
  { ok: true; request: KeyRequest } | { ok: false; why: "late"; request: KeyRequest } | { ok: false; why: Exclude<Why, "late"> };

export type CheckedPair = { ok: true; pair: KeyPair } | { ok: false; why: "update" | "signature" | "malformed" | "changed" };

export interface KeyCrypto {
  checkRequest(body: string, sig: string, pin: Pin | undefined, expected: Expected, nowSeconds: number): Checked;
  checkPair(body: string, sig: string, expected: Row): CheckedPair;
  /** Seals what the person typed, so that only the helper can open it. */
  sealAnswer(body: string, values: string[]): Promise<string>;
}

/** Where a device keeps its pins. */
export interface PinStore {
  get(key: string): Promise<string | undefined>;
  set(key: string, value: string): Promise<void>;
  remove(key: string): Promise<void>;
}

/** compared: the person just compared the words. warning: a request checked with this pin says something stronger. */
export type PinIntent = "compared" | "warning";

export interface KeyPins {
  /** The eight words to compare with the computer's screen. */
  words(pair: KeyPair): string[];
  readPin(store: PinStore, row: Row): Promise<Pin | undefined>;
  /**
   * Gives back the pin that is kept. Only "compared" makes or replaces one; "warning" only makes the warning of the same
   * pin stronger. Undefined: another pin or none stands there, and nothing changed.
   */
  savePin(store: PinStore, row: Row, pin: Pin, intent: PinIntent): Promise<Pin | undefined>;
}

/** What each screen about keys is handed. */
export interface KeyTools {
  crypto: KeyCrypto;
  pins: KeyPins;
  store: PinStore;
}
