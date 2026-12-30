/**
 * What the screens about keys are handed (@cadenza/key-card), as this package needs it: it builds on the transport only,
 * so it says here what it calls instead of importing it.
 */

/** Seconds a key may be used; 0 is once. */
export type Duration = 0 | 900 | 3600 | 86400;

export interface AskedField {
  name: string;
  /** passkey: nothing is typed; the person signs in themselves, in the agent's browser. */
  kind: "username" | "password" | "otp" | "token" | "other" | "passkey";
  label: string;
}

/** A request whose signature and computer were checked. Nothing else of a request may stand on a screen. */
export interface SignedRequest {
  helper: string;
  agent: string;
  asked: number;
  deadline: number;
  name: string;
  method: "env" | "stdin" | "fill";
  site: string;
  fields: AskedField[];
  submit: string;
  duration: Duration;
  why: string;
  argv: string[];
  program: string;
  folder: string;
  vars: string[];
  system: boolean;
  swap: boolean;
  unlocked: boolean;
  keeps: boolean;
  settings: boolean;
  input: boolean;
}

export interface KeyPin {
  pub: Uint8Array;
  server: string;
  name: string;
  user: string;
}

interface Place {
  server: string;
  account: string;
  machine: string;
}

export interface SignedPair {
  server: string;
  user: string;
  helper: string;
  public: Uint8Array;
}

export type WhyNot = "update" | "not-paired" | "changed" | "signature" | "malformed";

export interface KeyParts {
  crypto: {
    checkRequest(
      body: string,
      sig: string,
      pin: KeyPin | undefined,
      expected: Place & { id: string },
      nowSeconds: number,
    ): { ok: true; request: SignedRequest } | { ok: false; why: "late"; request: SignedRequest } | { ok: false; why: WhyNot };
    checkPair(body: string, sig: string, expected: Place): { ok: true; pair: SignedPair } | { ok: false; why: WhyNot };
    sealAnswer(body: string, values: string[], duration: Duration): Promise<string>;
  };
  pins: {
    words(pair: SignedPair): string[];
    readPin(store: unknown, row: Place): Promise<KeyPin | undefined>;
    savePin(store: unknown, row: Place, pin: KeyPin): Promise<KeyPin>;
    deletePin(store: unknown, row: Place): Promise<void>;
  };
  store: unknown;
}

export const nowSeconds = (): number => Math.floor(Date.now() / 1000);
