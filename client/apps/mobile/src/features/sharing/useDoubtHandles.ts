import { useEffect, useRef, useSyncExternalStore } from "react";
import type { PeopleList } from "@cadenza/app-state";

/** A @handle belongs to one server. When the field's people go to another one, each is marked to be looked at again. */
export function useDoubtHandles(people: PeopleList, server: { at: string; name: string } | undefined) {
  const { busy } = useSyncExternalStore(people.subscribe, people.getState);
  const before = useRef(server?.at);
  const at = server?.at;
  const name = server?.name;
  useEffect(() => {
    // While it sends nothing can be marked: after it, then.
    if (at === undefined || busy || before.current === at) return;
    const known = before.current !== undefined;
    before.current = at;
    if (known) people.doubtHandles(`On ${name} this can be somebody else. Press to check it.`);
  }, [people, busy, at, name]);
}
