/** Keep the choice shown in Via for the sheet and for sends already in progress. */
import { useLayoutEffect, useRef, useState } from "react";
import { viaChoice, type ShareCopies, type ShareSource, type Via } from "@cadenza/app-state";

export type ViaNow = ReturnType<typeof useVia>;

export function useVia(here: ShareSource, hosts: ShareCopies["hosts"]) {
  const [was, setWas] = useState<Via>({});
  const now = viaChoice(here, hosts, was);
  if (now.next !== was) setWas(now.next);
  const latest = useRef(was);
  useLayoutEffect(() => {
    latest.current = was;
  }, [was]);
  const current = () => !now.gone && latest.current === was;
  const setHostId = (chosen: string) => {
    if (now.gone || chosen !== now.hostId) setWas({ first: now.first, chosen });
  };
  return { ...now, chosen: was.chosen, current, setHostId };
}
