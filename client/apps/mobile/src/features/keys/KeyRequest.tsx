/** One request: its card while it waits, its receipt from then on. */
import { useEffect, useState } from "react";
import { readKeyRequest } from "@cadenza/app-state/keys/calls";
import { useApp } from "../../context";
import { KeyCard } from "./KeyCard";
import { KeyReceipt } from "./KeyReceipt";
import type { RequestSlot } from "./slots";

/** Shows nothing until the request is read, and nothing of one that isn't there. */
export function KeyRequest({ id, ...slot }: Omit<RequestSlot, "row" | "reload" | "show"> & { id: string }) {
  const { client } = useApp();
  const [row, setRow] = useState<RequestSlot["row"]>();
  const [reads, setReads] = useState(0);
  useEffect(() => readKeyRequest(client, id, setRow), [client, id, reads]);
  if (row?.id !== id) return null;
  const Slot = row.state === "waiting" ? KeyCard : KeyReceipt;
  return <Slot key={id} {...slot} row={row} show={setRow} reload={() => setReads((n) => n + 1)} />;
}
