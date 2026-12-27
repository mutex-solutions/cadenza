/** Stand-ins until the real ones exist: nothing passes a check, nothing is sealed, and pins last as long as the page. */
import { strongest } from "./strongest.ts";
import type { KeyCrypto, KeyPins, KeyTools, Pin, PinStore, Row } from "./types.ts";

const refusingCrypto: KeyCrypto = {
  checkRequest: () => ({ ok: false, why: "not-paired" }),
  checkPair: () => ({ ok: false, why: "signature" }),
  sealAnswer: () => Promise.reject(new Error("Sealing a key is not finished yet.")),
};

function memoryStore(): PinStore {
  const held = new Map<string, string>();
  return {
    get: async (key) => held.get(key),
    set: async (key, value) => void held.set(key, value),
    remove: async (key) => void held.delete(key),
  };
}

const keyOf = (row: Row) => JSON.stringify([row.account, row.machine]);
const samePub = (a: Uint8Array, b: Uint8Array) => a.length === b.length && a.every((byte, i) => byte === b[i]);

function memoryPins(): KeyPins {
  // One write at a time for each row: a warning must not land on a pin another write just replaced.
  const writes = new Map<string, Promise<unknown>>();
  const readPin = async (store: PinStore, row: Row): Promise<Pin | undefined> => {
    const raw = await store.get(keyOf(row));
    if (raw === undefined) return undefined;
    const kept = JSON.parse(raw) as Omit<Pin, "pub"> & { pub: number[] };
    return { ...kept, pub: new Uint8Array(kept.pub) };
  };
  return {
    words: () => [],
    readPin,
    savePin(store, row, pin, intent) {
      const write = async () => {
        const old = await readPin(store, row);
        const same = !!old && samePub(old.pub, pin.pub);
        let kept: Pin;
        if (intent === "compared") kept = same ? { ...pin, warn: strongest(pin.warn, old.warn) } : pin;
        else if (same && old.server === pin.server && old.user === pin.user) kept = { ...old, warn: strongest(old.warn, pin.warn) };
        else return undefined;
        await store.set(keyOf(row), JSON.stringify({ ...kept, pub: [...kept.pub] }));
        return kept;
      };
      const next = (writes.get(keyOf(row)) ?? Promise.resolve()).then(write, write);
      writes.set(keyOf(row), next);
      return next;
    },
  };
}

/** A set of its own for whoever asks. */
export const fakeKeyTools = (): KeyTools => ({ crypto: refusingCrypto, pins: memoryPins(), store: memoryStore() });
