/** What this device remembers of each computer whose words the person compared. */
import { PlainError } from "@cadenza/app-transport";
import type { Admin } from "@cadenza/app-transport/keysApi";
import { samePin } from "./computers.ts";
import { strongest } from "./strongest.ts";
import type { KeyPins, Pin, PinStore, Row } from "./types.ts";
import { words } from "./words.ts";

const WARNINGS: readonly unknown[] = ["no", "unknown", "yes"] satisfies Admin[];

/** The name a pin is kept under. A phone's secure store takes only these letters, and the ids come from a server. */
function nameOf(row: Row): string {
  for (const id of [row.account, row.machine])
    if (!/^[A-Za-z0-9_-]{1,64}$/.test(id)) throw new Error("not an id of an account or a computer");
  return `cadenza.key-pin.${row.account}.${row.machine}`;
}

const hex = (bytes: Uint8Array) => Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
const write = (p: Pin) => JSON.stringify({ pub: hex(p.pub), server: p.server, name: p.name, user: p.user, warn: p.warn });

/** What write wrote; anything else is no pin, and the words are compared again. */
function read(raw: string): Pin | undefined {
  let kept: Partial<Record<keyof Pin, unknown>> | null;
  try {
    kept = JSON.parse(raw) as typeof kept;
  } catch {
    return undefined;
  }
  const { pub, server, name, user, warn } = kept ?? {};
  if (typeof pub !== "string" || !/^([0-9a-f]{2}){32}$/.test(pub)) return undefined;
  if (typeof server !== "string" || typeof name !== "string" || typeof user !== "string") return undefined;
  if (!server || !name || !user || !WARNINGS.includes(warn)) return undefined;
  return { pub: Uint8Array.from(pub.match(/../g) ?? [], (b) => parseInt(b, 16)), server, name, user, warn: warn as Admin };
}

/** What a browser has and a phone may lack. */
interface Surroundings {
  navigator?: { locks?: { request<T>(name: string, work: () => Promise<T>): Promise<T> } };
  document?: unknown;
}

const running = new Map<string, Promise<unknown>>();

/**
 * One write of a pin at a time, from reading the old one to keeping the new. The tabs of a browser share their pins, so
 * they share the browser's own lock. A phone has one app and no such lock: there the writes wait for one another here.
 */
function inTurn<T>(name: string, write: () => Promise<T>): Promise<T> {
  const { navigator, document } = globalThis as Surroundings;
  if (navigator?.locks) return navigator.locks.request(name, write);
  // Another tab could write too.
  if (document) return Promise.reject(new PlainError("This browser can't keep this safely. Update the browser, then try again."));
  const turn = (running.get(name) ?? Promise.resolve()).then(write, write);
  running.set(name, turn);
  const done = () => void (running.get(name) === turn && running.delete(name));
  turn.then(done, done);
  return turn;
}

async function readPin(store: PinStore, row: Row): Promise<Pin | undefined> {
  const raw = await store.get(nameOf(row));
  return raw === undefined ? undefined : read(raw);
}

export const keyPins: KeyPins = {
  words,
  readPin,
  async savePin(store, row, pin, intent) {
    const name = nameOf(row);
    return inTurn(name, async () => {
      const old = await readPin(store, row);
      let kept: Pin;
      // The key alone counts here: another name, server or user of it takes no warning back.
      if (intent === "compared") kept = old && hex(old.pub) === hex(pin.pub) ? { ...pin, warn: strongest(pin.warn, old.warn) } : pin;
      else if (old && samePin(old, pin)) kept = { ...old, warn: strongest(old.warn, pin.warn) };
      else return undefined;
      const raw = write(kept);
      if (!read(raw)) throw new Error("this pin could not be read again");
      await store.set(name, raw);
      return kept;
    });
  },
};
