/** Settings → Keys for agents. Loaded only for a source that offers it, with its words. */
import { useState } from "react";
import { fakeKeyTools, type KeyPlace } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Segmented } from "@cadenza/ui-web";
import { KeyComputers } from "./KeyComputers.tsx";
import { KeyHistory } from "./KeyHistory.tsx";
import { KeyRequest } from "./KeyRequest.tsx";

export const title: string = agentKeys.title;
export const hint: string = agentKeys.hint;

const VIEWS = [
  { value: "computers", label: agentKeys.computers },
  { value: "history", label: agentKeys.history },
] as const;

/** part: what follows in the address: a request, or the computer to open at. */
export function KeySettings({ part }: { part?: string }) {
  const [at, setAt] = useState<KeyPlace>(() =>
    part?.startsWith("kr_") ? { view: "history", request: part } : { view: "computers", machine: part },
  );
  const [tools] = useState(fakeKeyTools);
  const toComputer = (machine: string) => setAt({ view: "computers", machine });
  return (
    <section className="set-section" aria-label={agentKeys.title}>
      <Segmented label={agentKeys.show} options={VIEWS} value={at.view} onChange={(view) => setAt({ view })} />
      {at.request ? (
        <KeyRequest {...tools} id={at.request} onOpenComputer={toComputer} />
      ) : at.view === "computers" ? (
        <KeyComputers {...tools} machine={at.machine} />
      ) : (
        <KeyHistory {...tools} onOpenComputer={toComputer} onOpenRequest={(request) => setAt({ view: "history", request })} />
      )}
    </section>
  );
}
