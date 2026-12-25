import { useEffect, useRef, type RefObject } from "react";
import { jsCall } from "../../lib/bridge";
import type { HostQuestion } from "../../lib/hostQuestions";

/** Gives the page the questions at its parts, again each time it loaded, and has it look for the one you go to. */
export function usePageQuestions(
  web: RefObject<{ injectJavaScript: (js: string) => void } | null>,
  page: { ready: boolean; loads: number; full: boolean; postId?: string },
  questions: HostQuestion[] | undefined,
  find: { id: string } | null | undefined,
): void {
  const { ready, loads, full, postId } = page;
  const asked = useRef<HostQuestion[] | undefined>(undefined);
  useEffect(() => {
    if (!ready || full || !postId || !questions || (!questions.length && !asked.current)) return;
    asked.current = questions;
    web.current?.injectJavaScript(jsCall("questions", postId, questions));
  }, [web, ready, loads, full, postId, questions]);
  const sought = useRef<typeof find>(null);
  useEffect(() => {
    // Once: a page that loads again must not take you back there.
    if (!ready || !find || find === sought.current) return;
    sought.current = find;
    web.current?.injectJavaScript(jsCall("where", find.id));
  }, [web, ready, find]);
}
