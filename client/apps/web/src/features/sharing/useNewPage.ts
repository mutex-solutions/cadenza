/**
 * What is chosen for the page to come, kept while Share is open, whichever pane shows. Where it will live follows the
 * rule of keepChosen: once that server is gone nothing is chosen until the person chooses.
 */
import { useLayoutEffect, useState } from "react";
import {
  keepChosen,
  PageConnections,
  placeKey,
  publishPlaces,
  type Chosen,
  type PageChoices,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { shareDestPref, syncNewCopiesPref } from "../../app/prefs.ts";

const begin = (hostId: string): PageChoices => ({ hostId, name: "", days: 0, sync: syncNewCopiesPref.get() });

export type NewPage = ReturnType<typeof useNewPage>;

export function useNewPage(here: ShareSource, hosts: ShareCopies["hosts"]) {
  const [connections] = useState(() => new PageConnections());
  useLayoutEffect(() => connections.update(hosts), [connections, hosts]);
  const { places, connect } = publishPlaces(here, hosts);
  const start = places.find((p) => p.address === shareDestPref.get()) ?? places[0];
  const [was, setWas] = useState<Chosen>({ opening: "", id: undefined, asks: false });
  const ids = places.map((p) => ({ id: placeKey(p) }));
  const now = keepChosen(was, ids, "", start && placeKey(start));
  // Set while drawing: nothing in between shows the choice before.
  if (now !== was) setWas(now);
  const [choices, setChoices] = useState(() => begin(start?.hostId ?? ""));
  return {
    connections,
    places,
    connect,
    /** None once that server is gone. */
    place: places.find((p) => placeKey(p) === now.id),
    choices,
    change: (c: PageChoices) => {
      setChoices(c);
      const p = places.find((x) => x.hostId === c.hostId);
      // One that went meanwhile is chosen too, and so asked about: the one before is not taken instead.
      setWas({ ...now, id: p ? placeKey(p) : c.hostId || "here" });
    },
    /** The page is made: its name and its end were for that one. */
    made: () => setChoices((c) => (c === choices ? begin(c.hostId) : c)),
  };
}
