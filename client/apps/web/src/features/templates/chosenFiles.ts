// The files chosen since the page loaded: the server gives an uploaded file out only once it is saved in something.
import { ApiError } from "@cadenza/app-transport";

const chosen = new Map<string, File>();
const links = new Map<string, string>();

export const keepChosen = (sha256: string, file: File) => void chosen.set(sha256, file);
export const chosenFile = (sha256: string): File | undefined => chosen.get(sha256);

/** A link to a chosen file. One for as long as the page is open: what is drawn with it can be drawn again. */
export function chosenLink(sha256: string): string | undefined {
  const file = chosen.get(sha256);
  if (file && !links.has(sha256)) links.set(sha256, URL.createObjectURL(file));
  return links.get(sha256);
}

type Resolve = (sha256: string, name?: string) => Promise<string>;
const DRAWN = /\.(webp|jpe?g|png|mp4)$/i;

/**
 * Links for the page beside a form. A picture of a form kept from before a reload is not given out until the page is
 * made: its place stays empty, for nothing failed.
 */
export const unsavedLinks =
  (resolve: Resolve): Resolve =>
  async (sha256, name) => {
    try {
      return chosenLink(sha256) ?? (await resolve(sha256, name));
    } catch (e) {
      if (e instanceof ApiError && e.kind === "not_found" && DRAWN.test(name ?? "")) return new Promise<never>(() => undefined);
      throw e;
    }
  };
