/** Sending to everybody in a people field: what came of the last press, also when Share was closed meanwhile. */
import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from "react";
import { copiesNotSentLine, copiesSentLine, PeopleList, readRecipient, type SendResult } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

export function useSending(send: (people: PeopleList) => Promise<SendResult | undefined>, onDone: () => void) {
  const { toaster } = useServices();
  const [people] = useState(() => new PeopleList(readRecipient));
  const { busy, typed } = useSyncExternalStore(people.subscribe, people.getState);
  const [result, setResult] = useState({ sent: "", failed: "", typed: "", press: 0 });
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => void (open.current = false);
  }, []);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const done = await send(people);
    if (!done) return;
    onDone();
    const now = { sent: copiesSentLine(done), failed: copiesNotSentLine(done), typed: people.getState().typed };
    if (open.current) setResult(({ press }) => ({ ...now, press: press + 1 }));
    else if (done.failed.length) toaster.show(copiesNotSentLine(done, true));
  };
  return {
    people,
    busy,
    submit,
    nobody: !(typed || people.count()),
    /** Changes with each press, so the same refusal comes into view again. */
    press: result.press,
    sent: !busy && !result.failed ? result.sent : "",
    // It goes once something else is typed.
    failed: !busy && (!typed || typed === result.typed) ? result.failed : "",
  };
}
