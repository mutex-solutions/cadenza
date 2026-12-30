/** What the screens about keys for agents are handed: how a request is checked, and what this device remembers. */
export type Duration = 0 | 900 | 3600 | 86400;
export interface Field {
  name: string;
  /** passkey: nothing is typed; the person signs in themselves, in the agent's browser. */
  kind: "username" | "password" | "otp" | "token" | "other" | "passkey";
  label: string;
}
export interface KeyRequest extends Context {
  v: 2;
  kind: "key";
  id: string;
  helper: string;
  agent: string;
  session: string;
  asked: number;
  deadline: number;
  name: string;
  method: "env" | "stdin" | "fill";
  site: string;
  fields: Field[];
  submit: string;
  duration: Duration;
  why: string;
  argv: string[];
  program: string;
  folder: string;
  /** NAME=value: what the agent added for the program. */
  vars: string[];
  /** Only the system's owner can change the program or a folder above it. */
  system: boolean;
  /** That computer's swap may be readable. */
  swap: boolean;
  /** Its helper couldn't lock its own memory, so what is entered may be swapped to the disk. */
  unlocked: boolean;
  /** The browser's profile stays, with what is filled in. */
  keeps: boolean;
  /** The program reads settings of its folder or the home by itself. */
  settings: boolean;
  /** The agent can send the program input, and with it more to do. */
  input: boolean;
  suite: string;
  key: Uint8Array;
}

/** Where a helper belongs. */
interface Context {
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
}

/** account: this device's own sign-in. machine: the row it opened. */
export interface Row {
  /** Missing for a pin kept before servers had separate names. */
  server?: string;
  account: string;
  machine: string;
}

/** id: the row's own. The server's address comes from the pin. */
export interface Expected extends Row {
  id: string;
}

type Why = "update" | "not-paired" | "changed" | "signature" | "malformed" | "late";

/** A late request passed every other check, so a receipt may show it; nothing is sent for it. */
export type Checked =
  { ok: true; request: KeyRequest } | { ok: false; why: "late"; request: KeyRequest } | { ok: false; why: Exclude<Why, "late"> };

export type CheckedPair = { ok: true; pair: KeyPair } | { ok: false; why: "update" | "signature" | "malformed" | "changed" };

export interface KeyCrypto {
  checkRequest(body: string, sig: string, pin: Pin | undefined, expected: Expected, nowSeconds: number): Checked;
  checkPair(body: string, sig: string, expected: Row): CheckedPair;
  /** Seals what the person typed, so that only the helper can open it. */
  sealAnswer(body: string, values: string[], duration: Duration): Promise<string>;
}

/** Where a device keeps its pins. */
export interface PinStore {
  get(key: string): Promise<string | undefined>;
  set(key: string, value: string): Promise<void>;
  remove(key: string): Promise<void>;
}

export interface KeyPins {
  /** The eight words to compare with the computer's screen. */
  words(pair: KeyPair): string[];
  readPin(store: PinStore, row: Row): Promise<Pin | undefined>;
  savePin(store: PinStore, row: Row, pin: Pin): Promise<Pin>;
  deletePin(store: PinStore, row: Row): Promise<void>;
}
/** What each screen about keys is handed. */
export interface KeyTools {
  crypto: KeyCrypto;
  pins: KeyPins;
  store: PinStore;
}
