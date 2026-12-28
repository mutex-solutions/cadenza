/** Settings → Keys for agents. Loaded only for a source that offers it, with its words. */
import { useState } from "react";
import { keyPins, type KeyPlace, type KeyTools } from "@cadenza/key-card";
import { keyCrypto } from "@cadenza/key-card/seal";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Button, Icon, Segmented } from "@cadenza/ui-web";
import { KeyComputers } from "./KeyComputers.tsx";
import { KeyHistory } from "./KeyHistory.tsx";
import { KeyRequest } from "./KeyRequest.tsx";
import { browserPins } from "./pinStore.ts";

export const title: string = agentKeys.title;
export const hint: string = agentKeys.hint;

const VIEWS = [
  { value: "computers", label: agentKeys.computers },
  { value: "history", label: agentKeys.history },
] as const;

const tools: KeyTools = { crypto: keyCrypto, pins: keyPins, store: browserPins };

/** part: what follows in the address: a request, or the computer to open at. */
export function KeySettings({ part }: { part?: string }) {
  const [at, setAt] = useState<KeyPlace>(() =>
    part?.startsWith("kr_") ? { view: "history", request: part } : { view: "computers", machine: part },
  );
  const toComputer = (machine: string) => setAt({ view: "computers", machine });
  return (
    <section className="set-section" aria-label={agentKeys.title}>
      <Segmented label={agentKeys.show} options={VIEWS} value={at.view} onChange={(view) => setAt({ view })} />
      {at.request ? (
        <>
          <Button variant="link" icon={<Icon name="back" size={18} />} onClick={() => setAt({ view: "history" })}>
            {agentKeys.toHistory}
          </Button>
          <KeyRequest {...tools} id={at.request} onOpenComputer={toComputer} />
        </>
      ) : at.view === "computers" ? (
        <KeyComputers {...tools} machine={at.machine} />
      ) : (
        <KeyHistory {...tools} onOpenComputer={toComputer} onOpenRequest={(request) => setAt({ view: "history", request })} />
      )}
    </section>
  );
}
