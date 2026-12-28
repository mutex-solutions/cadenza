import type { Client } from "@cadenza/app-transport";
import { retryDelay } from "./retry.ts";
import { askServer, type Feature } from "./serverFeatures.ts";

/**
 * For what a screen offers: tells whether the server names the feature once it has said so, and asks again while it
 * can't be asked, so a server that restarts is never taken for an older one. Returns how to stop.
 */
export function whenServerSays(client: Pick<Client, "call">, feature: Feature, tell: (yes: boolean) => void): () => void {
  let live = true;
  let later: ReturnType<typeof setTimeout> | undefined;
  const ask = async (tries: number) => {
    const yes = await askServer(client, feature);
    if (!live) return;
    if (yes === undefined) later = setTimeout(() => void ask(tries + 1), retryDelay(tries));
    else tell(yes);
  };
  void ask(0);
  return () => {
    live = false;
    clearTimeout(later);
  };
}
