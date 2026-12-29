/** Where a new page will live, by the rule of keepChosen: once that server is gone nothing is chosen until the person chooses. */
import { useState } from "react";
import { keepChosen, placeKey, type Chosen, type PublishPlace } from "@cadenza/app-state";

export function useChosenPlace(places: readonly PublishPlace[], start: PublishPlace | undefined) {
  const [was, setWas] = useState<Chosen>({ opening: "", id: undefined, asks: false });
  const ids = places.map((p) => ({ id: placeKey(p) }));
  const now = keepChosen(was, ids, "", start && placeKey(start));
  // Set while drawing: nothing in between shows the choice before.
  if (now !== was) setWas(now);
  return {
    place: places.find((p) => placeKey(p) === now.id),
    /** One that went meanwhile is chosen too, and so asked about: the one before is not taken instead. */
    choose: (hostId: string) => {
      const p = places.find((x) => x.hostId === hostId);
      setWas({ ...now, id: p ? placeKey(p) : hostId || "here" });
    },
  };
}
