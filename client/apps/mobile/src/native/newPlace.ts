// The place chosen for new notes and uploads, kept on this phone and never synced (lib/newPlace.ts says what it holds).
import { useEffect, useState } from "react";
import { ASK_AGAIN, placeOfSource } from "../lib/newPlace";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

const KEY = STORE_KEYS.newPlace;

/** The choice, or "" (ask every time) when there is none or it can't be read. */
export async function savedPlace(): Promise<string> {
  return (await secureStore.getItemAsync(KEY).catch(() => null)) ?? "";
}

export async function savePlace(place: string): Promise<void> {
  if (place) await secureStore.setItemAsync(KEY, place);
  else await secureStore.deleteItemAsync(KEY);
}

/** The source was removed from this phone: the phone asks again. */
export async function forgetPlace(sourceId: string): Promise<void> {
  if ((await savedPlace()) === placeOfSource(sourceId)) await savePlace(ASK_AGAIN).catch(() => undefined);
}

/** The person answered where something goes: kept with the tick. Without it, one source left needs no more questions. */
export async function placeAnswered(sourceId: string, keep: boolean): Promise<void> {
  if (keep) await savePlace(placeOfSource(sourceId)).catch(() => undefined);
  else if ((await savedPlace()) === ASK_AGAIN) await savePlace("").catch(() => undefined);
}

/** The choice, read again each time `when` changes; undefined until it is read. */
export function useSavedPlace(when?: unknown): string | undefined {
  const [read, setRead] = useState<{ when: unknown; place: string }>();
  useEffect(() => {
    let live = true;
    void savedPlace().then((place) => live && setRead({ when, place }));
    return () => {
      live = false;
    };
  }, [when]);
  // One read for something else is not the answer, not even for one picture.
  return read && read.when === when ? read.place : undefined;
}
