/** An id made on the device, for what is kept or sent from it. */
export function newId(): string {
  return [...globalThis.crypto.getRandomValues(new Uint8Array(12))].map((b) => b.toString(16).padStart(2, "0")).join("");
}
