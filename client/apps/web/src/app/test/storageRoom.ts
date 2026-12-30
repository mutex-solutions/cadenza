import { vi } from "vitest";

const real = localStorage;

/** How much this browser keeps now, as browsers count it: names and texts. */
export const keptNow = () => Object.keys(real).reduce((n, k) => n + k.length + (real.getItem(k) ?? "").length, 0);

/** Gives the browser room for so much and no more, until roomAgain. */
export function roomFor(limit: number): void {
  onWrites((key, value, was) => {
    const more = (value ?? "").length - (was === null ? -key.length : was.length);
    if (more > 0 && keptNow() + more > limit) throw new DOMException("full", "QuotaExceededError");
  });
}

/** Tells before of every write, null for a removal, with what was there. What it throws refuses the write. */
export function onWrites(before: (key: string, value: string | null, was: string | null) => void): void {
  const own: Partial<Storage> = {
    setItem(key: string, value: string) {
      before(key, value, real.getItem(key));
      real.setItem(key, value);
    },
    removeItem(key: string) {
      before(key, null, real.getItem(key));
      real.removeItem(key);
    },
  };
  vi.stubGlobal("localStorage", new Proxy(real, { get: (_, k) => (k in own ? own[k as "setItem"] : Reflect.get(real, k)) }));
}

export const roomAgain = () => void vi.stubGlobal("localStorage", real);
