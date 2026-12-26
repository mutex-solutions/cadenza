/** Leaving the button behind also leaves behind any copy still waiting for an address. */
import { useLayoutEffect, useRef } from "react";
import { beginLinkCopy } from "@cadenza/app-state";

export function useLinkCopy() {
  const pending = useRef<ReturnType<typeof beginLinkCopy>>(undefined);
  useLayoutEffect(() => () => pending.current?.cancel(), []);
  return () => {
    pending.current = beginLinkCopy();
    return pending.current.current;
  };
}
