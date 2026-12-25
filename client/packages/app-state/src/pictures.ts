/** Settings → Pictures: whether this account keeps PNG pictures sharp, and its words. */
import { ApiError, type Client } from "@cadenza/app-transport";

/** The biggest picture a server stores; a sharp one over it is made smaller instead. */
export const MAX_PICTURE_BYTES = 25 * 1024 * 1024;

/** How long an upload waits to hear the choice. */
const ASK_MS = 5000;

export const pictureWords = {
  title: "Pictures",
  hint: "Smaller files, or sharp",
  small: "Smaller files",
  sharp: "Keep sharp",
  smallNote: "Screenshots and photos are made smaller. Small text can get blurry.",
  sharpNote:
    "Screenshots and other PNG pictures stay as sharp as they are, up to 25 MB each. They take more space. Photos are still made smaller.",
  scope: "For new pictures from you and your agents. An agent makes them smaller until its CLI is updated.",
} as const;

/** What to say once a choice is saved. */
export const pictureToast = (sharp: boolean) => (sharp ? "New PNG pictures stay sharp" : "New pictures are made smaller");

/** What each account's server last said, and how many saves began or ended (odd: one is running). A read beside a save may be out of date. */
const heard = new WeakMap<object, { keep?: boolean; saves: number }>();

function heardFrom(client: object) {
  const h = heard.get(client) ?? { saves: 0 };
  heard.set(client, h);
  return h;
}

/** Forgets what this client's account chose, for when somebody else signs in with it. */
export function forgetPictures(client: object): void {
  heard.delete(client);
}

/** Reads the account's choice; one saved while the server was answering counts instead. */
export async function readPictures(client: Pick<Client, "call">, signal?: AbortSignal): Promise<boolean> {
  const h = heardFrom(client);
  const saves = h.saves;
  const { keep_sharp } = await (signal ? client.call("pictures", { signal }) : client.call("pictures"));
  if (saves % 2 || h.saves !== saves) return h.keep ?? keep_sharp;
  return (h.keep = keep_sharp);
}

/** Saves the account's choice. After a failure nobody knows what the server kept, so the last answer is forgotten. */
export async function savePictures(client: Pick<Client, "call">, keep: boolean): Promise<boolean> {
  const h = heardFrom(client);
  h.saves++;
  h.keep = undefined;
  try {
    const { keep_sharp } = await client.call("pictures-set", { body: { keep_sharp: keep } });
    return (h.keep = keep_sharp);
  } finally {
    h.saves++;
  }
}

/**
 * Whether to keep a PNG sharp for this account. A server from before the choice (404) wants it smaller. When it can't
 * be asked, the last answer counts, and without one the picture stays sharp: that can be undone, a blurred one can't.
 */
async function keepsSharp(client: Pick<Client, "call">): Promise<boolean> {
  const stop = new AbortController();
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    const late = new Promise<never>((_, reject) => {
      timer = setTimeout(() => {
        stop.abort();
        reject(new Error("no answer"));
      }, ASK_MS);
    });
    return await Promise.race([readPictures(client, stop.signal), late]);
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return false;
    return heardFrom(client).keep ?? true;
  } finally {
    clearTimeout(timer);
  }
}

/** Asks for the account's choice when the first PNG needs it, and once for all the pictures of one upload. */
export function sharpChoice(client: Pick<Client, "call">): () => Promise<boolean> {
  let answer: Promise<boolean> | undefined;
  return () => (answer ??= keepsSharp(client));
}
