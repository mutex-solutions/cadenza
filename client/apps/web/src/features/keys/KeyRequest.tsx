/** One request: its card while it waits, its receipt from then on. */
import { useEffect, useState } from "react";
import { readKeyRequest } from "@cadenza/app-state/keys/calls";
import { useServices } from "../../app/services.tsx";
import { KeyCard } from "./KeyCard.tsx";
import { KeyReceipt } from "./KeyReceipt.tsx";
import type { RequestSlot } from "./slots.ts";

/** Shows nothing until the request is read, and nothing of one that isn't there. */
export function KeyRequest({ id, ...slot }: Omit<RequestSlot, "row" | "reload" | "show"> & { id: string }) {
  const { client } = useServices();
  const [row, setRow] = useState<RequestSlot["row"]>();
  const [reads, setReads] = useState(0);
  useEffect(() => readKeyRequest(client, id, setRow), [client, id, reads]);
  if (row?.id !== id) return null;
  const Slot = row.state === "waiting" ? KeyCard : KeyReceipt;
  return <Slot key={id} {...slot} row={row} show={setRow} reload={() => setReads((n) => n + 1)} />;
}
