/** A field for several people and its Send, wherever it goes: what is typed, whether it sends now, and who didn't get it. */
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { AccessibilityInfo } from "react-native";
import { copiesNotSentLine, copiesSentLine, type PeopleList, type SendResult } from "@cadenza/app-state";
import { useSay } from "./said";

export function usePeopleSend(people: PeopleList, sendAll: () => Promise<SendResult | undefined>, onDone: () => void, hasReceipt = false) {
  const say = useSay();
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
    // The box of the one person says the same already: only a screen reader still needs the line.
    const inBox = done.failed.length === 1 && done.lost?.length === 1;
    const line = copiesNotSentLine(done);
    if (inBox && open.current) AccessibilityInfo.announceForAccessibility(line);
    setFailed({ line: inBox ? "" : line, typed: people.getState().typed });
    if (done.failed.length && !open.current) say(copiesNotSentLine(done, true));
    else {
      const receipt = copiesSentLine(done, hasReceipt && open.current);
      if (receipt) say(receipt);
    }
  }
  return {
    busy,
    empty: !typed && !people.count(),
    // Gone once the next person is typed: it is about the ones before.
    failed: !busy && (!typed || typed === failed.typed) ? failed.line : "",
    send,
  };
}
