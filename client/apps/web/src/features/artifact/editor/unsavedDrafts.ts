// This browser's unsaved canvas text (UnsavedDrafts), shared by its tabs, and the browser's question before the page
// goes while there is some. A lock per open editor tells the other tabs whose text is still being typed.
import { UnsavedDrafts } from "@cadenza/app-state";
import { words } from "../../../app/unsentStore.ts";
import { forgetWords, HOME, markOf, signInAt, unsavedKept } from "../../../app/unsentWords.ts";

const lockOf = (slot: string) => `cadenza.draft/${slot}`;
/** The locks this page holds, and how to let go of them. */
const held = new Map<string, () => void>();
/** The texts other pages have open, as of the last look. */
let elsewhere = new Set<string>();

/** Whose text this page has in each source: the mark as its editors opened. */
const marks = new Map<string, string>();

const drafts = new UnsavedDrafts({
  all: (source) => words.all(source, "draft"),
  put: (source, slot, text) => words.keep(source, "draft", slot, text, signInAt(marks.get(source) ?? markOf(source))),
  remove: (source, slot) => words.drop(source, "draft", slot),
  busy: (_, slot) => elsewhere.has(lockOf(slot)) && !held.has(slot),
});

/** Only a page opened over https or on localhost has locks. Without them two tabs may ask once too often. */
const locks = (): LockManager | undefined => (navigator as Partial<Navigator>).locks;

function hold(slot: string): void {
  if (held.has(slot)) return;
  held.set(slot, () => undefined);
  void locks()
    ?.request(lockOf(slot), () => (held.has(slot) ? new Promise<void>((done) => held.set(slot, done)) : undefined))
    .catch(() => undefined);
}

function release(slot: string): void {
  held.get(slot)?.();
  held.delete(slot);
}

/** Learns which texts other pages have open; run it before takeUnsaved. */
export async function lookElsewhere(): Promise<void> {
  const now = await locks()
    ?.query()
    .catch(() => undefined);
  elsewhere = new Set((now?.held ?? []).flatMap((l) => l.name ?? []));
}

/** Runs f while no other page runs one. */
export async function aloneInBrowser(f: () => Promise<void>): Promise<void> {
  const run = async () => {
    await lookElsewhere();
    await f();
  };
  await (locks()?.request("cadenza.save-drafts", run) ?? run());
}

/** Asks before the page is left: for a `beforeunload` listener. */
export function askBeforeLeaving(e: BeforeUnloadEvent): void {
  e.preventDefault();
  e.returnValue = "";
}

export function watchUnsaved(): void {
  if (drafts.size) window.addEventListener("beforeunload", askBeforeLeaving);
  else window.removeEventListener("beforeunload", askBeforeLeaving);
}

/** This browser's drafts, without those of anyone who left since, here or in another tab. */
export function unsavedDrafts(): UnsavedDrafts {
  for (const [source, mark] of marks) {
    if (mark === markOf(source)) continue;
    marks.delete(source);
    drafts.forget(source);
    watchUnsaved();
  }
  return drafts;
}

type Owner = ReturnType<UnsavedDrafts["owner"]>;

/** Who is typing in this source now. */
export function draftOwner(source = HOME): Owner {
  const all = unsavedDrafts();
  marks.set(source, markOf(source));
  return all.owner(source);
}

export const isHere = (owner: Owner): boolean => unsavedDrafts().isHere(owner);

/** Puts the text of an open editor in the browser's storage. */
export const shelveUnsaved: UnsavedDrafts["shelve"] = (owner, slot, key, draft) => {
  const shelved = unsavedDrafts().shelve(owner, slot, key, draft);
  if (shelved) hold(slot);
  return shelved;
};

/** Keeps text as its editor closes. */
export const keepUnsaved: UnsavedDrafts["keep"] = (owner, key, draft, slot) => {
  const kept = unsavedDrafts().keep(owner, key, draft, slot);
  if (slot) release(slot);
  watchUnsaved();
  if (kept) unsavedKept();
  return kept;
};

export const takeUnsaved: UnsavedDrafts["take"] = (owner, key, client) => {
  const draft = unsavedDrafts().take(owner, key, client);
  if (draft) hold(draft.slot);
  watchUnsaved();
  return draft;
};

export function doneWithUnsaved(owner: Owner, slot: string): void {
  unsavedDrafts().done(owner, slot);
  release(slot);
}

export const newSlot = (): string => drafts.slot();

/** Everyone's text goes, in every source; with storageStays only from this page. */
export function forgetUnsavedDrafts(storageStays = false): void {
  if (!storageStays) forgetWords();
  marks.clear();
  drafts.forget();
  watchUnsaved();
}

export type { Owner as DraftOwner };
