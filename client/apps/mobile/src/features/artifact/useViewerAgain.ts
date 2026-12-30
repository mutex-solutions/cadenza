import { useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { AppState } from "react-native";
import { jsCall } from "../../lib/bridge";

/** How long after a refusal the page asks the server again (ms): soon the first time, then at most four times a minute. */
const FIRST_WAIT = 5_000;
const NEXT_WAIT = 15_000;

/**
 * When the server refused the viewer or a part of it, has the page ask again until it is there. Each refusal the page
 * tells of leads to one more question, and none is asked while the app is behind.
 */
export function useViewerAgain(web: RefObject<{ injectJavaScript: (js: string) => void } | null>) {
  /** Counts the refusals; 0 when nothing is missing. */
  const [refusals, setRefusals] = useState(0);
  const [behind, setBehind] = useState(() => AppState.currentState === "background" || AppState.currentState === "inactive");
  useEffect(() => {
    const sub = AppState.addEventListener("change", (s) => setBehind(s !== "active"));
    return () => sub.remove();
  }, []);
  const asked = useRef(false);
  useEffect(() => {
    if (!refusals || behind) return;
    const timer = setTimeout(
      () => {
        asked.current = true;
        web.current?.injectJavaScript(jsCall("again"));
      },
      asked.current ? NEXT_WAIT : FIRST_WAIT,
    );
    return () => clearTimeout(timer);
  }, [web, refusals, behind]);
  return useMemo(() => ({ refused: () => setRefusals((n) => n + 1), there: () => setRefusals(0) }), []);
}
