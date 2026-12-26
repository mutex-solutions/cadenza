import { useState } from "react";
import { sendVia, viaChoice, type ShareCopies, type ShareSource } from "@cadenza/app-state";

export type Via = ReturnType<typeof useVia>;

/** Where copies go through. A chosen server that is gone stays chosen, so nothing goes another way unasked. */
export function useVia(here: ShareSource, hosts: ShareCopies["hosts"]) {
  const [chosen, setHostId] = useState("");
  const options = sendVia(here, hosts);
  const gone = !!chosen && !options.some((v) => v.value === chosen);
  const { hostId, pick } = viaChoice(options, chosen);
  const name = options.find((v) => v.value === hostId)?.label ?? here.name;
  return { options, hostId: gone ? chosen : hostId, chosen, name, pick, gone, setHostId };
}
