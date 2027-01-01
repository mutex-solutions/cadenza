import { useEffect, useEffectEvent, useRef, useState } from "react";
import type { Client } from "@cadenza/app-transport";
import { signedInAs } from "@cadenza/app-state";
import { ownerOf } from "../../app/syncOwner.ts";

/**
 * Who is signed in at the other source settings sync through: undefined until it has answered, "" when it doesn't say.
 * Asked again when the sign-in there changes, and when again does.
 */
export function useSignedInThere(via: Client | null, through: string, again: boolean): string | undefined {
  const person = via && through ? ownerOf(through) : "";
  const [heard, setHeard] = useState({ person: "", name: "" });
  useEffect(() => {
    if (!via || !person) return;
    let live = true;
    void signedInAs(via).then((name) => {
      if (live) setHeard({ person, name });
    });
    return () => {
      live = false;
    };
  }, [via, person, again]);
  if (!person) return "";
  return heard.person === person ? heard.name : undefined;
}

/** Calls close when somebody else signs in there, as in another tab, while asking: the question was about the last one. */
export function useSomebodyElse(via: Client | null, through: string, asking: boolean, close: () => void): void {
  const person = via && through ? ownerOf(through) : "";
  const askedOf = useRef(person);
  const closes = useEffectEvent(close);
  useEffect(() => {
    if (asking && askedOf.current !== person) closes();
    askedOf.current = person;
  }, [asking, person]);
}
