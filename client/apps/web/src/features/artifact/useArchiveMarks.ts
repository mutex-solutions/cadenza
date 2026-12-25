import { useEffect, useRef } from "react";
import { UnsentMarks, type Words } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { subscribeAnswers, useAnswers } from "./cards/answers.ts";

const marks = new WeakMap<object, UnsentMarks>();

/** The marks of one server. The tabs of this browser tell each other whose words are gone, as they share one mark there. */
function marksOf(client: ConstructorParameters<typeof UnsentMarks>[0], read: (key: string) => Words): UnsentMarks {
  const tabs = typeof BroadcastChannel === "function" ? new BroadcastChannel("cadenza.unsent") : undefined;
  const made = new UnsentMarks(client, read, subscribeAnswers, (id) => tabs?.postMessage(id));
  if (tabs) tabs.onmessage = (e) => made.goneElsewhere(String(e.data));
  return made;
}

/** Tells the server while words for this artifact wait here to be sent, so that no agent archives it. */
export function useUnsentMark(id: string, view: ThreadView | undefined): void {
  const { client } = useServices();
  // The words of the source on screen, which this client signs in to.
  const { read } = useAnswers();
  const opened = useRef<string>(undefined);
  useEffect(() => {
    if (!view || view.thread.id !== id) return;
    const of = marks.get(client) ?? marksOf(client, read);
    marks.set(client, of);
    of.shown(view, opened.current !== id);
    opened.current = id;
  }, [client, read, id, view]);
}
