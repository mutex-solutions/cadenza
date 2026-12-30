/** Screen stand-ins: no answers, and pins last only as long as the test. */
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import vectors from "../testdata/vectors.json";
import { keyChecks, readRequest } from "../wire.ts";
import { fromBase64 } from "../text.ts";
import { keyPins } from "../pin.ts";
import type { KeyCrypto, KeyTools, PinStore } from "../types.ts";

const refusingCrypto: KeyCrypto = {
  checkRequest: () => ({ ok: false, why: "not-paired" }),
  checkPair: () => ({ ok: false, why: "signature" }),
  sealAnswer: () => Promise.reject(new Error("The stand-in seals nothing.")),
};

function memoryStore(): PinStore {
  const held = new Map<string, string>();
  return {
    get: async (key) => held.get(key),
    set: async (key, value) => void held.set(key, value),
    remove: async (key) => void held.delete(key),
  };
}

export const fakeKeyTools = (): KeyTools => ({ crypto: { ...refusingCrypto }, pins: keyPins, store: memoryStore() });

/** Pass the pin only after simulating comparison. Use the row's asked time as the test clock. */
export function fakeKeyCard(kind: "token" | "fill" | "otp" | "passkey", on: boolean) {
  const { body, sig } = kind === "token" ? { body: vectors.request, sig: vectors.sig } : vectors[kind];
  const request = readRequest(body);
  if (typeof request === "string") throw new Error("bad example");
  const { id, account, machine, server, asked } = request;
  const row: KeyRequestRow = {
    ...vectors.owner.row,
    id,
    asked,
    request: body,
    sig,
    state: "waiting",
    result: "",
    mine: false,
    given: 0,
    duration: 0,
    until: 0,
    closed: 0,
    confirmed: 0,
    unknown: 0,
    did_not_run: 0,
    runs: [],
  };
  const pin = { pub: fromBase64(vectors.helper_public)!, server, name: row.name, user: vectors.words_user };
  const tools = fakeKeyTools();
  if (on) tools.crypto = { ...tools.crypto, ...keyChecks };
  return {
    row,
    tools,
    pin,
    pair: { body: vectors.pair, sig: vectors.pair_sig },
    expected: { id, account, machine },
    features: on ? ["agent-keys-v2"] : [],
  };
}
