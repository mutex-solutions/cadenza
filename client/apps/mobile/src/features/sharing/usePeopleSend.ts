/** A field for several people and its Send, wherever it goes: what is typed, whether it sends now, and who didn't get it. */
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { copiesNotSentLine, copiesSentLine, type PeopleList, type SendResult } from "@cadenza/app-state";
import { useShell } from "../../app/shell";

export function usePeopleSend(people: PeopleList, sendAll: () => Promise<SendResult | undefined>, onDone: () => void) {
  const { toast } = useShell();
  const { busy, typed } = useSyncExternalStore(people.subscribe, people.getState);
  const [failed, setFailed] = useState({ line: "", typed: "" });
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => void (open.current = false);
  }, []);
  async function send() {
    const done = await sendAll();
    if (!done) return;
    onDone();
    setFailed({ line: copiesNotSentLine(done), typed: people.getState().typed });
    if (!done.failed.length) toast(copiesSentLine(done));
    else if (!open.current) toast(copiesNotSentLine(done, true));
  }
  return {
    busy,
    empty: !typed && !people.count(),
    // Gone once the next person is typed: it is about the ones before.
    failed: !busy && (!typed || typed === failed.typed) ? failed.line : "",
    send,
  };
}
