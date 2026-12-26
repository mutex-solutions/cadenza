// What sources.ts and registry.ts share, so that neither imports the other: the first load has this file and sources.ts.
import { isHostedAddress } from "@cadenza/app-state";
import type { SourcesState } from "./sourceModel.ts";

export const LIST_KEY = "cadenza.sources";
export const HOME_NAME_KEY = "cadenza.source-home";
/** Sign-outs the other servers have not heard of (owedSignOuts.ts). */
export const OWED_KEY = "cadenza.source-signouts";
export const CALLBACK_PATH = "/sources/callback";

/** What this server is called until it is renamed here: the hosted service by its own name. */
export function homeNameOf(origin: string): string {
  return isHostedAddress(origin) ? "Cadenza Hosted" : "Home";
}

/** The state before anything is known: no other source, this server under its name. */
export function emptySources(homeName: string): SourcesState {
  return { enabled: false, sources: [], homeMode: "", homeName, hostedOff: false, session: "", only: null, adding: false, addingUrl: "" };
}

/** The SourceRegistry class once registry.ts has loaded; its type would lead back there. */
let registry: unknown;
const waiting = new Set<(R: unknown) => void>();

/** Called by registry.ts as it loads, so a file that imports it can use Sources.full at once. */
export function registryLoaded(R: unknown): void {
  registry = R;
  for (const f of waiting) f(R);
  waiting.clear();
}

/** Calls f with the class: at once when it is here, or as it loads. */
export function whenRegistryLoads(f: (R: unknown) => void): void {
  if (registry) f(registry);
  else waiting.add(f);
}
