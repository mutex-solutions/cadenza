/** What this device remembers of each computer whose words the person compared. */
import { sha256 } from "@noble/hashes/sha2.js";
import { PlainError } from "@cadenza/app-transport";
import type { KeyPins, Pin, PinStore, Row } from "./types.ts";
import { words } from "./words.ts";

/** The name a pin is kept under. A phone's secure store takes only these letters, and the ids come from a server. */
function nameOf(row: Row): string {
  for (const id of [row.account, row.machine])
    if (!/^[A-Za-z0-9_-]{1,64}$/.test(id)) throw new Error("not an id of an account or a computer");
  const base = `cadenza.key-pin.${row.account}.${row.machine}`;
  return row.server ? `${base}.${hex(sha256(new TextEncoder().encode(row.server)))}` : base;
}

const hex = (bytes: Uint8Array) => Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
const write = (p: Pin) => JSON.stringify({ pub: hex(p.pub), server: p.server, name: p.name, user: p.user });

/** What write wrote; anything else is no pin, and the words are compared again. */
function read(raw: string): Pin | undefined {
  let kept: Partial<Record<keyof Pin, unknown>> | null;
  try {
    kept = JSON.parse(raw) as typeof kept;
  } catch {
    return undefined;
  }
  const { pub, server, name, user } = kept ?? {};
  if (typeof pub !== "string" || !/^([0-9a-f]{2}){32}$/.test(pub)) return undefined;
  if (typeof server !== "string" || typeof name !== "string" || typeof user !== "string") return undefined;
  if (!server || !name || !user) return undefined;
  return { pub: Uint8Array.from(pub.match(/../g) ?? [], (b) => parseInt(b, 16)), server, name, user };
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
  let raw = await store.get(nameOf(row));
  if (raw === undefined && row.server) raw = await store.get(nameOf({ account: row.account, machine: row.machine }));
  const pin = raw === undefined ? undefined : read(raw);
  return !row.server || pin?.server === row.server ? pin : undefined;
}

export const keyPins: KeyPins = {
  words,
  readPin,
  async savePin(store, row, pin) {
    const name = nameOf(row);
    return inTurn(name, async () => {
      const raw = write(pin);
      if (!read(raw)) throw new Error("this pin could not be read again");
      await store.set(name, raw);
      return pin;
    });
  },
  async deletePin(store, row) {
    const name = nameOf(row);
    return inTurn(name, async () => {
      if (row.server) {
        const old = { account: row.account, machine: row.machine };
        if ((await readPin(store, old))?.server === row.server) await store.remove(nameOf(old));
      }
      await store.remove(name);
    });
  },
};
