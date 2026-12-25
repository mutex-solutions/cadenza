import { useEffect, useState } from "react";
import { notes } from "./notes";

/** How many notes this phone holds for a source whose text the source has not got. Signing out deletes them. */
export function useWaitingNotes(sourceId: string): number {
  const [count, setCount] = useState(0);
  useEffect(() => {
    let live = true;
    const store = notes.of(sourceId);
    const read = () =>
      void store.list().then(
        (all) => live && setCount(all.filter((n) => n.unsent).length),
        () => undefined,
      );
    read();
    const stop = store.subscribe(read);
    return () => {
      live = false;
      stop();
    };
  }, [sourceId]);
  return count;
}
