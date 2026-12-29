// A small picture read by the app itself, so that every address on the way to it is one of its source's.
import type { FileAt } from "@cadenza/app-transport";
import { smallFile } from "../smallFile";

export interface Picture {
  /** Where it is in the end. */
  at: string;
  /** Its bytes as base64; not there for a big one, which the phone draws from where it is. */
  base64?: string;
}

const READ_MS = 60_000;
/** How many bytes become text in one go: a call takes only so many arguments. */
const PART = 8192;

function base64Of(bytes: Uint8Array): string {
  let text = "";
  for (let i = 0; i < bytes.length; i += PART) text += String.fromCharCode(...bytes.subarray(i, i + PART));
  return btoa(text);
}

/** Reads the picture at url, only from addresses ok takes. Of one over max bytes only its place is given. */
export async function pictureAt(url: string, ok: FileAt, max: number): Promise<Picture> {
  let at = url;
  const own: FileAt = async (next) => {
    const takes = await ok(next);
    if (takes) at = next;
    return takes;
  };
  const bytes = await smallFile(url, own, max, READ_MS);
  return bytes ? { at, base64: base64Of(bytes) } : { at };
}
