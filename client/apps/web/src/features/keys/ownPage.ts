// The screens about keys show nothing until they are on their own page (app/keysPage.ts).
import { needsReload } from "../../app/staleChunks.ts";

const KEY = "cadenza.keysPageAsked";

/** Loads this address again when own is false. When that didn't help before, the person is told to reload. */
export function ownPageOnly(own: boolean): void {
  try {
    if (own) return sessionStorage.removeItem(KEY);
    if (!sessionStorage.getItem(KEY)) {
      sessionStorage.setItem(KEY, "1");
      return location.reload();
    }
  } catch {
    // Without storage nobody knows whether it was tried.
  }
  if (!own) void needsReload();
}
