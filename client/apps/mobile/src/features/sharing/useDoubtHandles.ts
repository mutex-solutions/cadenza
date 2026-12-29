import { useEffect, useRef, useSyncExternalStore } from "react";
import type { PeopleList } from "@cadenza/app-state";

/**
 * A @handle belongs to one server. When the field's people go to another one, each is marked to be looked at again.
 * chosen: what was picked by hand.
 */
export function useDoubtHandles(people: PeopleList, server: { at: string; name: string } | undefined, chosen: string | undefined) {
  const { busy } = useSyncExternalStore(people.subscribe, people.getState);
  const before = useRef({ at: server?.at, chosen });
  const at = server?.at;
  const name = server?.name;
  useEffect(() => {
    // While it sends nothing can be marked: after it, then.
    if (at === undefined || busy) return;
    const was = before.current;
    before.current = { at, chosen };
    if (was.at === undefined || was.at === at) return;
    // What is still typed goes to the server picked by hand, but not to one that only took the place of another.
    people.doubtHandles(`On ${name} this could be someone else. Press to check.`, was.chosen === chosen);
  }, [people, busy, at, name, chosen]);
}
