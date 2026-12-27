/** A comment is often written far below the question it raises. Says so, and leads there, when that is out of sight. */
import { useEffect, useRef } from "react";
import { S } from "@cadenza/strings";
import type { MentionQuestion } from "@cadenza/app-transport/api";
import { useServices } from "../../../app/services.tsx";
import { mentionAskId } from "./MentionAsk.tsx";

export function useMissedNotice(questions?: MentionQuestion[]) {
  const { toaster } = useServices();
  const known = useRef<Set<string>>(undefined);
  useEffect(() => {
    if (!questions) return;
    const own = questions.filter((q) => q.by_kind === "owner");
    const before = known.current;
    known.current = new Set(own.map((q) => q.place + q.person.id));
    // Those already waiting when the page opened are at its top, where reading begins.
    if (!before) return;
    for (const { place, person } of own) {
      if (before.has(place + person.id)) continue;
      const at = document.getElementById(mentionAskId(person.id))?.getBoundingClientRect();
      if (!at || (at.bottom > 0 && at.top < innerHeight)) continue;
      const show = () => {
        const card = document.getElementById(mentionAskId(person.id));
        card?.scrollIntoView({ block: "center" });
        card?.focus({ preventScroll: true });
      };
      toaster.news(S.sharing.mentionMissed(person.handle), show, S.sharing.mentionShow);
    }
  }, [questions, toaster]);
}
