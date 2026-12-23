// Forgets everything one account left in this browser and in this page. Loaded only when someone else signs in or the
// account is deleted. How the browser looks and behaves (theme, text size, keys, grouping) is nobody's content: it stays.
import { forgetUnsavedDrafts } from "../features/artifact/editor/unsavedDrafts.ts";
import { forgetAnswers } from "../features/artifact/cards/answers.ts";
import { ACCOUNT_KEY, write } from "./kept.ts";
import { foldedPref, shareDestPref, syncNewCopiesPref } from "./prefs.ts";
import type { Services } from "./services.tsx";
import { forgetSync } from "./settingsSync.ts";

export async function forgetAccount({ library, recent, sources, sync }: Services): Promise<void> {
  recent.show(false);
  recent.clear();
  forgetUnsavedDrafts();
  forgetAnswers();
  forgetSync();
  foldedPref.set("");
  shareDestPref.set("");
  syncNewCopiesPref.set(false);
  sources.forgetDevice();
  library.stop();
  await sync.clear();
}

/** The account was deleted: nobody comes back for its things. */
export async function forgetDeletedAccount(services: Services): Promise<void> {
  await forgetAccount(services);
  write(ACCOUNT_KEY, null);
}
