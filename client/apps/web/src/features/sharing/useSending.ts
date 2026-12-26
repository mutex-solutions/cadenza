/** Sending to everybody in a people field: what came of the last press, also when Share was closed meanwhile. */
import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from "react";
import { copiesNotSentLine, copiesSentLine, NameLine, PeopleList, readRecipient, type SendResult } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

export function useSending(
  send: (people: PeopleList, line: NameLine) => Promise<SendResult | undefined>,
  onDone: () => void,
  /** The source that knows the @names: `at` tells one from another, `host` is its id here ("" is this one). */
  server: { at: string; name: string; host: string },
) {
  const { client, toaster } = useServices();
  const [people] = useState(() => new PeopleList(readRecipient));
  // The @name it goes out under, on that source.
  const [line] = useState(() => new NameLine(client));
  const { busy, typed } = useSyncExternalStore(people.subscribe, people.getState);
  const [result, setResult] = useState({ sent: "", failed: "", inBox: false, typed: "", press: 0 });
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => void (open.current = false);
  }, []);
  const before = useRef(server.at);
  useEffect(() => {
    if (before.current === server.at) return;
    before.current = server.at;
    people.doubtHandles(`On ${server.name} this can be somebody else. Press to check it.`);
  }, [people, server.at, server.name]);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const done = await send(people, line);
    if (!done) return;
    onDone();
    const now = {
      sent: copiesSentLine(done),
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
    typed,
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
