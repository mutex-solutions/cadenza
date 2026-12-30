// What this phone remembers about notes. Settings sync carries how new ones start and the notice seen, nothing else.
import { useEffect, useState } from "react";
import { askServerHas, serverHas } from "@cadenza/app-state";
import { PlainError, type Client } from "@cadenza/app-transport";
import { STORE_KEYS, notesFeatureKey } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

type Flag = "notesNoticeSeen" | "notesVim" | "hardwareKeyboard" | "notesOnPhone";

const read = (key: string) => secureStore.getItemAsync(key).catch(() => null);
/** A choice that can't be written holds nothing up: it is as before after a restart. */
const quiet = (p: Promise<void>) => p.catch(() => undefined);

/** In place of the last person's choice of how notes start: without it, what settings sync kept would be read as one. */
const FORGOTTEN = "";

/** Whether settings sync carries a choice of how notes start. */
async function syncedStart(): Promise<boolean> {
  try {
    const kept = JSON.parse((await read(STORE_KEYS.settingsSyncStamps)) ?? "{}") as { notes?: { notes_start?: number } };
    return !!kept.notes?.notes_start;
  } catch {
    return false;
  }
}

type Choice = (key: "notes_start" | "everything_seen", value: string | boolean) => void;
const listeners = new Set<Choice>();
/** A press counts even if the next one returns to the previous value. */
export function onNoteChoice(f: Choice) {
  listeners.add(f);
  return () => void listeners.delete(f);
}

export const notePrefs = {
  flag: async (name: Flag): Promise<boolean> => (await read(STORE_KEYS[name])) === "1",
  setFlag(name: Flag, on: boolean, bySync = false): Promise<void> {
    if (name === "notesNoticeSeen" && !bySync) listeners.forEach((f) => f("everything_seen", on));
    const KEY = STORE_KEYS[name];
    return quiet(on ? secureStore.setItemAsync(KEY, "1") : secureStore.deleteItemAsync(STORE_KEYS[name]));
  },
  /** How the person chose that new notes start; undefined when nobody did. */
  async chosenStart(): Promise<"level" | "owner" | undefined> {
    const start = await read(STORE_KEYS.notesStart);
    if (start === "owner" || start === "level") return start;
    if (start === FORGOTTEN) return undefined;
    // Before 0.3.16 "level" was the default, and a choice of it that came by sync left only its stamp.
    return (await syncedStart()) ? "level" : undefined;
  },
  /** "owner": a new note is Only you and hidden from agents until the person allows it. "level": it follows the access level, so agents see its title. */
  start: async (): Promise<"level" | "owner"> => (await notePrefs.chosenStart()) ?? "owner",
  setStart(start: "level" | "owner", bySync = false): Promise<void> {
    if (!bySync) listeners.forEach((f) => f("notes_start", start));
    return quiet(secureStore.setItemAsync(STORE_KEYS.notesStart, start));
  },
  /** The person left this phone: the next one hasn't chosen how notes start, nor seen the notice. Fails when a choice stays. */
  async forget(): Promise<void> {
    await Promise.all([
      secureStore.setItemAsync(STORE_KEYS.notesStart, FORGOTTEN),
      secureStore.deleteItemAsync(STORE_KEYS.notesNoticeSeen),
    ]);
  },
  /** Whether the choices were forgotten and none was made since: what settings sync kept of them doesn't count. */
  forgotten: async (): Promise<boolean> => (await read(STORE_KEYS.notesStart)) === FORGOTTEN,
  /** Whether the source was ever heard to save canvases by itself. */
  hasNotes: async (sourceId: string): Promise<boolean> => (await read(notesFeatureKey(sourceId))) === "1",
  setHasNotes(sourceId: string, yes: boolean): void {
    if (yes) void quiet(secureStore.setItemAsync(notesFeatureKey(sourceId), "1"));
    else void quiet(secureStore.deleteItemAsync(notesFeatureKey(sourceId)));
  },
};

/**
 * Whether a source's canvases save themselves (the server feature "notes"). A source that said so once is
 * remembered, so its notes open without a connection. One that can't be asked and never said so counts as an older
 * server: it keeps drafts and Publish, and is never asked to keep a version.
 */
export async function sourceHasNotes(sourceId: string, client: Pick<Client, "call">): Promise<boolean> {
  if (await notePrefs.hasNotes(sourceId)) return true;
  const yes = await serverHas(client, "notes");
  if (yes) notePrefs.setHasNotes(sourceId, true);
  return yes;
}

/** The source runs a version that would take a note for a draft and publish it: it is sent none. */
export class TooOldForNotes extends PlainError {
  constructor(sourceName: string) {
    super(`${sourceName} runs a version older than 0.3.7, which doesn't support notes.`);
    this.name = "TooOldForNotes";
  }
}

/**
 * Asked before a note is sent: what the phone remembers is only good for opening one without a connection. Throws
 * TooOldForNotes, or what went wrong when the source can't be asked. again: also when it said yes a moment ago.
 */
export async function needNotes(source: { id: string; name: string; client: Pick<Client, "call"> }, again = false): Promise<void> {
  const yes = await askServerHas(source.client, "notes", again);
  notePrefs.setHasNotes(source.id, yes);
  if (!yes) throw new TooOldForNotes(source.name);
}

/** A remembered flag; undefined until it is read. */
export function useNoteFlag(name: Flag): [boolean | undefined, (on: boolean) => void] {
  const [on, setOn] = useState<boolean>();
  useEffect(() => {
    let live = true;
    void notePrefs.flag(name).then((v) => live && setOn(v));
    return () => {
      live = false;
    };
  }, [name]);
  return [
    on,
    (next) => {
      setOn(next);
      void notePrefs.setFlag(name, next);
    },
  ];
}
