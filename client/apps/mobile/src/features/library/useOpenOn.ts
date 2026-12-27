import { useEffect, useState } from "react";
import { useShell } from "../../app/shell";
import { PHONE } from "../../lib/notes/store";

/**
 * What a sheet of the library is open for, by the source it is of. It closes when the sign-in there ends: its title
 * is not left for whoever has the phone next. What only this phone has is of no source and stays open.
 */
export function useOpenOn<T>(sourceOf: (on: T) => string): [T | null, (on: T | null) => void] {
  const { conns, list } = useShell().sources;
  const [on, setOn] = useState<T | null>(null);
  const id = on === null ? undefined : sourceOf(on);
  const live = id !== undefined && (id === PHONE || (!!list?.some((s) => s.id === id) && conns[id]?.signedIn !== false));
  useEffect(() => {
    if (on !== null && !live) setOn(null);
  }, [on, live]);
  return [live ? on : null, setOn];
}
