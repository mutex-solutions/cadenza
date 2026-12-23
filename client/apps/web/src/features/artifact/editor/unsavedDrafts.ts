// This page's unsaved canvas text (UnsavedDrafts), and the browser's question before the page goes while there is some.
import { UnsavedDrafts } from "@cadenza/app-state";
import type { Services } from "../../../app/services.tsx";

const drafts = new UnsavedDrafts();

/** Asks before the page is left: for a `beforeunload` listener. */
export function askBeforeLeaving(e: BeforeUnloadEvent): void {
  e.preventDefault();
  e.returnValue = "";
}

function watch(): void {
  if (drafts.size) window.addEventListener("beforeunload", askBeforeLeaving);
  else window.removeEventListener("beforeunload", askBeforeLeaving);
}

/** Who is typing at home, or in another source: there every sign-in, maybe someone else's, has a new client. */
export function draftOwner({ source, client }: Pick<Services, "source" | "client">): object {
  return drafts.owner(source ? client : "home");
}

export const isHere: UnsavedDrafts["isHere"] = (owner) => drafts.isHere(owner);

export const keepUnsaved: UnsavedDrafts["keep"] = (owner, key, draft) => {
  const kept = drafts.keep(owner, key, draft);
  watch();
  return kept;
};

export const takeUnsaved: UnsavedDrafts["take"] = (owner, key) => {
  const draft = drafts.take(owner, key);
  watch();
  return draft;
};

export function forgetUnsavedDrafts(): void {
  drafts.forget();
  watch();
}
