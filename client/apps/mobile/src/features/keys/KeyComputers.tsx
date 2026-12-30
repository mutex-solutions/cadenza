/** The computers that may ask, as a list or one of them. The rules and calls are in @cadenza/app-state/keys/computers. */
import { useState } from "react";
import { computerState, KeyComputers as Computers } from "@cadenza/app-state/keys/computers";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { CommandText } from "./CommandText";
import { KeyBox } from "./KeyBox";
import { KeyComputer } from "./KeyComputer";
import { tools } from "./tools";
import { useWatched } from "./useWatched";

const words = agentKeys.computers;

export function KeyComputers(props: {
  machine?: string;
  /** Opened to compare its words, as from a request. */
  compare?: boolean;
  onOpen: (machine: string) => void;
  /** Its words were compared, or it is gone: whoever opened it goes on. */
  onDone: () => void;
}) {
  const { client } = useApp();
  const [made, setMade] = useState(() => ({ client, list: new Computers(client, tools) }));
  if (made.client !== client) setMade({ client, list: new Computers(client, tools) });
  const { list } = made;
  const { computers, busy, error, failed } = useWatched(list);
  const wrong = failed ?? error;
  const one = props.machine === undefined ? undefined : computers?.find((c) => c.machine === props.machine);
  const all = computers?.length ? (
    <CellGroup>
      {computers.map((c) => (
        <Cell key={c.machine} icon="computer" title={c.name} sub={computerState(c)} chevron onPress={() => props.onOpen(c.machine)} />
      ))}
    </CellGroup>
  ) : computers ? (
    <>
      <Note>{words.none}</Note>
      <KeyBox kind="once" label={words.terminal}>
        <CommandText command={words.pair} />
      </KeyBox>
    </>
  ) : null;
  const gone = (
    <>
      <Note>{words.gone}</Note>
      {all}
    </>
  );
  return (
    <>
      {wrong ? <Note tone="error">{errorText(wrong)}</Note> : null}
      {error ? <LinkButton label={agentKeys.tryAgain} onPress={() => void list.load()} /> : null}
      {props.machine !== undefined && computers ? (
        <KeyComputer
          key={props.machine}
          computer={one}
          gone={gone}
          list={list}
          busy={busy}
          compare={!!props.compare}
          onDone={props.onDone}
        />
      ) : (
        all
      )}
    </>
  );
}
