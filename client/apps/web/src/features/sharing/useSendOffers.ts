/** The people the field of a sending form offers. Only this source offers any: those on another one aren't known here. */
import { useSyncExternalStore, type FormEvent } from "react";
import { useOffers } from "../names/useOffers.tsx";
import type { useSending } from "./useSending.ts";

export function useSendOffers(
  { people, line, host, typed, boxes, submit }: ReturnType<typeof useSending>,
  /** Named in each row when there are several sources to send through. */
  server?: string,
) {
  const { field } = useSyncExternalStore(line.subscribe, line.getState);
  const offers = useOffers({
    typed,
    chosen: boxes,
    on: !host,
    onlyKnown: field === "known",
    server,
    onPick: (name) => people.choose(name),
  });
  return {
    offers,
    field,
    submit: (e: FormEvent) => {
      offers.close();
      return submit(e);
    },
  };
}
