/** Sending to everybody in a people field: what came of the last press, also when Share was closed meanwhile. */
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type FormEvent } from "react";
import { copiesNotSentLine, copiesSentLine, NameLine, PeopleList, readRecipient, type SendResult } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

export function useSending(
  send: (people: PeopleList, line: NameLine) => Promise<SendResult | undefined>,
  onDone: () => void,
  /**
   * The source that knows the @names: `at` tells one from another, `host` is its id here ("" is this one). `chosen` is
   * what was picked by hand, where there is a choice.
   */
  server: { at: string; name: string; host: string; chosen?: string },
  hasReceipt = false,
) {
  const { client, toaster } = useServices();
  const [people] = useState(() => new PeopleList(readRecipient));
  // The @name it goes out under, on that source.
  const [line] = useState(() => new NameLine(client));
  const { boxes, busy, typed } = useSyncExternalStore(people.subscribe, people.getState);
  const [result, setResult] = useState({ sent: "", failed: "", inBox: false, typed: "", press: 0 });
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => void (open.current = false);
  }, []);
  const { at, name, chosen } = server;
  const before = useRef({ at, chosen });
  useLayoutEffect(() => {
    if (busy) return;
    const was = before.current;
    before.current = { at, chosen };
    if (was.at === at) return;
    // What is still typed goes to the source picked by hand, but not to one that only took the place of another.
    people.doubtHandles(`On ${name} this could be someone else. Press to check.`, was.chosen === chosen);
  }, [people, busy, at, name, chosen]);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const done = await send(people, line);
    if (!done) return;
    onDone();
    const now = {
      sent: copiesSentLine(done, hasReceipt),
      failed: copiesNotSentLine(done),
      inBox: done.failed.length === 1 && done.lost?.length === 1,
      typed: people.getState().typed,
    };
    if (open.current) setResult(({ press }) => ({ ...now, press: press + 1 }));
    else if (done.failed.length) toaster.show(copiesNotSentLine(done, true));
  };
  return {
    people,
    line,
    host: server.host,
    /** The name of that source, when it is another one. */
    on: server.at && server.name,
    typed,
    boxes,
    busy,
    submit,
    nobody: !(typed || people.count()),
    /** Changes with each press, so the same refusal comes into view again. */
    press: result.press,
    sent: busy ? "" : result.sent,
    // It goes once something else is typed.
    failed: !busy && (!typed || typed === result.typed) ? result.failed : "",
    /** The box of the one person says the same already: only a screen reader still needs the line. */
    failedInBox: result.inBox,
  };
}
