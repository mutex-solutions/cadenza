import { useLayoutEffect, useRef, useState } from "react";
import { beforeLeaving, useSearch, useStep } from "../../app/router.tsx";
import { putSearch, searchHere } from "../../app/searchAddress.ts";
import { useServices } from "../../app/services.tsx";

/** Safari takes 100 changes of the address in 10 seconds, also those of a click on a link: a held key must leave some. */
const PAUSE = 250;

/**
 * The library page's search is in its address (/?q=plan), so a reload and the browser's Back bring it back. An
 * artifact's address stays without it: that one is copied and sent. Call it before the library is first fetched.
 */
export function useSearchAddress(): void {
  const { library } = useServices();
  const { q } = library.getState().filters;
  useSearch(); // draws again when the address changes
  const here = searchHere();
  const step = useStep();
  // Back and Forward lead to the search that was there, also to none. A click on the library's name keeps the one there is.
  const taken = useRef(0);
  // The search both sides last agreed on: whichever differs from it is the newer one.
  const agreed = useRef("");
  const written = useRef(0);
  const [tries, again] = useState(0);
  useLayoutEffect(() => {
    const stepped = step !== 0 && step !== taken.current;
    taken.current = step;
    if (here !== undefined && (stepped || (here && here !== agreed.current))) {
      agreed.current = here;
      putSearch(here); // from now on it is this sign-in's
      if (here === q) return;
      library.setFilters((f) => ({ ...f, q: here }));
      void library.reload();
    } else if (q !== here) {
      const now = Date.now();
      // An address that changed by itself (a click on the library's name) gets the search at once.
      if (now - written.current >= PAUSE || here !== agreed.current) {
        written.current = now;
        if (putSearch(q)) {
          agreed.current = q;
          return;
        }
      }
      const later = setTimeout(() => again((n) => n + 1), PAUSE);
      const stay = beforeLeaving(() => void putSearch(q));
      return () => {
        clearTimeout(later);
        stay();
      };
    }
  }, [library, q, here, step, tries]);
  // Signing out leaves the address: the next person must not find your words in it.
  useLayoutEffect(
    () => () => {
      if (location.pathname === "/") putSearch("");
    },
    [],
  );
}
