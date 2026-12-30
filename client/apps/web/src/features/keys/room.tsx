/**
 * The room the group of keys had in the library when it was last there. It is kept from the first moment of the next
 * visit, so that the rows below stay where they are when the group comes.
 */
import { read, write } from "../../app/kept.ts";

const KEY = "cadenza.keys-room";

/** In pixels; 0 when no key was in use. */
export const keysRoom = (): number => Math.min(2_000, Number(read(KEY)) || 0);
export const keepKeysRoom = (height: number): void => write(KEY, height ? String(height) : null);

export function KeysRoom() {
  const height = keysRoom();
  return height > 0 && <div style={{ height }} />;
}
