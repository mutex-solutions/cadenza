/**
 * Letting an agent's program use a key is unfinished and off, unless a server says otherwise. The apps have nothing of it
 * then: no row, no screen, and its code is not loaded.
 */
import type { Client } from "@cadenza/app-transport";
import { askVersion, lastAnswer, lastHeard, whenHeard } from "../serverFeatures.ts";

const named = (features: readonly string[] | undefined) => !!features?.includes("agent-keys-v2");

/**
 * Whether the source at url offers keys, as far as is known now: the one place that decides it. Undefined: it never
 * answered, or named them and then gave no answer. Only over HTTPS: a key would cross the network.
 * Read it when you act, not before you wait for something: what a source said is taken back by what it says next.
 */
export function keysKnown(client: object, url: string): boolean | undefined {
  const last = lastHeard(client);
  // A failure doesn't turn a no into a maybe.
  const features = last ?? lastAnswer(client);
  if (!features) return undefined;
  if (!url.startsWith("https://") || !named(features)) return false;
  return last ? true : undefined;
}

/**
 * Asks the source now. It gives no answer back, not even that there was none: a question sent later may have been
 * answered first, so what counts is what keysKnown says after it.
 */
export async function askKeys(client: Pick<Client, "call">): Promise<void> {
  await askVersion(client).catch(() => undefined);
}

/** Whether the source named keys when it last answered. One that then gave no answer may still have them. */
export const namedKeys = (client: object): boolean => named(lastAnswer(client));

/** Asks the source now if it named keys before. One that never did gets no question about them. */
export async function askKeysAgain(client: Pick<Client, "call">): Promise<void> {
  if (namedKeys(client)) await askKeys(client);
}

/** Tells what is known of the source's keys each time it was asked something, whoever asked. Returns how to stop. */
export function whenKeysKnown(client: object, url: string, tell: (offered: boolean | undefined) => void): () => void {
  return whenHeard(client, () => tell(keysKnown(client, url)));
}

/** How often a source is asked again while something about its keys is on show. */
const ASK_AGAIN_MS = 30_000;

/** Loads the screens for the source on show if it offers keys, and shows null in every other case. */
export interface KeySwitch {
  /** url: the address of the source on show, or null where no keys are offered. */
  show(url: string | null): Promise<void>;
}

/**
 * Keeps the screens for the source on show, and closes them as soon as it doesn't name keys any more or can't be asked,
 * whoever asked it. url: its address, or null while nothing of its keys may show. tell: the same yes and no. Returns
 * how to stop.
 */
export function followKeys(
  client: Pick<Client, "call">,
  url: string | null,
  keys: KeySwitch,
  tell: (offered: boolean) => void,
): () => void {
  if (url === null) {
    void keys.show(null);
    return () => undefined;
  }
  let timer: ReturnType<typeof setInterval> | undefined;
  const stop = () => {
    clearInterval(timer);
    timer = undefined;
  };
  const hear = (offered: boolean | undefined) => {
    // A source that said no is left alone. One that gave no answer may still have them, if it ever named them.
    if (offered !== undefined) stop();
    if (offered || (offered === undefined && namedKeys(client))) timer ??= setInterval(() => void askKeys(client), ASK_AGAIN_MS);
    void keys.show(offered ? url : null);
    tell(!!offered);
  };
  const unheard = whenKeysKnown(client, url, hear);
  hear(keysKnown(client, url));
  return () => {
    unheard();
    stop();
  };
}

/** failed: told why the screens could not be loaded. */
export function keySwitch<T>(load: () => Promise<T>, draw: (screens: T | null) => void, failed: (e: unknown) => void): KeySwitch {
  let on: string | null = null;
  return {
    async show(url) {
      if (url === on) return;
      on = url;
      draw(null);
      if (url === null) return;
      try {
        const screens = await load();
        if (on === url) draw(screens);
      } catch (e) {
        // The next answer of the source loads them again.
        if (on === url) on = null;
        failed(e);
      }
    },
  };
}
