/** Hold space through both destination and sender reads, but never reopen it just because another press began. */
import { useState } from "react";
import { useApp } from "../../context";
import { useNameLine } from "../names/useNameLine";

export function useSendLine(host: string, off: boolean, touching: boolean, waiting = false) {
  const { client } = useApp();
  const [read, setRead] = useState("");
  const line = useNameLine(client, host, off, setRead);
  if (read && (!line || read !== host)) setRead("");
  const loading = waiting || (!!line && read !== host);
  const [reserve, setReserve] = useState(loading);
  if (reserve !== loading && (loading || !touching)) setReserve(loading);
  return { line, reserve };
}
