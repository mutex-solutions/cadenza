/** One request: its card while it waits, its receipt from then on. */
import { useEffect, useState } from "react";
import { readKeyRequest, type ReadRequest } from "@cadenza/app-state/keys/calls";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { KeyCard } from "./KeyCard";
import { KeyReceipt } from "./KeyReceipt";
import type { RequestSlot } from "./slots";

/** Shows nothing until the request is read, and nothing of one that isn't there. */
export function KeyRequest({ id, ...slot }: Omit<RequestSlot, "row" | "reload" | "show"> & { id: string }) {
  const { client } = useApp();
  const [read, setRead] = useState<ReadRequest>({});
  const [reads, setReads] = useState(0);
  const reload = () => setReads((n) => n + 1);
  useEffect(() => readKeyRequest(client, id, setRead), [client, id, reads]);
  if (read.id !== id) return null;
  if (read.error)
    return (
      <>
        <Note tone="error">{errorText(read.error)}</Note>
        <LinkButton label={S.names.again} onPress={reload} />
      </>
    );
  const { row } = read;
  if (row?.id !== id) return null;
  const Slot = row.state === "waiting" ? KeyCard : KeyReceipt;
  return <Slot key={id} {...slot} row={row} show={(now) => setRead({ id, row: now })} reload={reload} />;
}
