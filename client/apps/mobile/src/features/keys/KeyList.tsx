/** The requests of one source: all of them, or with use what is in use now, each with Stop. */
import { useState } from "react";
import type { Client } from "@cadenza/app-transport";
import { KeyRequests } from "@cadenza/app-state/keys/requests";
import { inUseRows, requestRows, rowFace } from "@cadenza/app-state/keys/receipt";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { errorText, useApp } from "../../context";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { KeyRow } from "./KeyRow";
import { tools } from "./tools";
import { useNow } from "./useNow";
import { useWatched } from "./useWatched";

/** The list of one source. everyMs: how often it is read again. */
export function useKeyRequests(client: Client, everyMs?: number) {
  // Another source, or another sign-in, never shows the rows of the one before.
  const [made, setMade] = useState(() => ({ client, list: new KeyRequests(client, tools, everyMs) }));
  if (made.client !== client) setMade({ client, list: new KeyRequests(client, tools, everyMs) });
  return { list: made.list, state: useWatched(made.list) };
}

export function KeyList({ use, onOpen }: { use: boolean; onOpen: (id: string) => void }) {
  const { list, state } = useKeyRequests(useApp().client);
  const { rows, stopping, error, failed } = state;
  const now = useNow();
  const shown = rows && (use ? inUseRows(rows) : requestRows(rows));
  return (
    <>
      {failed ? <Note tone="error">{errorText(failed)}</Note> : null}
      {error ? (
        <>
          <Note tone="error">{errorText(error)}</Note>
          <LinkButton label={agentKeys.tryAgain} onPress={() => void list.load()} />
        </>
      ) : null}
      {shown?.length ? (
        <CellGroup>
          {shown.map((known) => (
            <KeyRow
              key={known.row.id}
              face={rowFace(known, now, use)}
              onOpen={() => onOpen(known.row.id)}
              onStop={use ? () => void list.stop(known.row.id) : undefined}
              stopping={stopping === known.row.id}
            />
          ))}
        </CellGroup>
      ) : null}
      {shown && !shown.length ? <Note>{use ? agentKeys.emptyUse : agentKeys.emptyRequests}</Note> : null}
    </>
  );
}
