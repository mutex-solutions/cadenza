import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { keyCalls } from "@cadenza/app-state/keys/calls";
import { buttonWord, callsOf, computerButtons, Computers, pairingWords, type Computer } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Button, Confirm, ErrorText, Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { PairHelper } from "./PairHelper.tsx";
import type { ComputerSlot } from "./slots.ts";

/** The computers with a helper, and the only buttons that allow, block or remove one. */
export function KeyComputers({ machine, crypto, pins, store }: ComputerSlot) {
  const { client } = useServices();
  const list = useMemo(
    () =>
      new Computers(
        { crypto, pins, store },
        callsOf(async () => (await client.call("me")).owner_id, keyCalls(client)),
      ),
    [client, crypto, pins, store],
  );
  const { computers, open, comparing, busy, error } = useSyncExternalStore(list.subscribe, list.getState);
  useEffect(() => list.start(machine), [list, machine]);
  const [removing, setRemoving] = useState<Computer | null>(null);
  return (
    <>
      {!comparing && <ErrorText error={error} onRetry={computers ? undefined : () => void list.load()} />}
      {computers?.length === 0 && <p className="set-hint">{pairingWords.none}</p>}
      {!!computers?.length && (
        <ul className="set-cells">
          {computers.map((c) => (
            <li key={c.row.machine}>
              <ComputerCell computer={c} open={open === c.row.machine} onToggle={() => void list.toggle(c.row.machine)} />
              {open === c.row.machine && (
                <div className="set-form">
                  <ComputerNotes computer={c} />
                  <div className="btn-row">
                    {computerButtons(c).map((button) => (
                      <Button
                        key={button}
                        small
                        variant={button === "remove" ? "danger" : "sec"}
                        disabled={busy}
                        onClick={() => (button === "remove" ? setRemoving(c) : void list.press(button, c))}
                      >
                        {buttonWord(agentKeys, button, c.name)}
                      </Button>
                    ))}
                  </div>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      {comparing && (
        <PairHelper
          key={comparing.computer.row.statement}
          {...comparing}
          busy={busy}
          error={error}
          onSame={(name, oneLogin) => void list.same(name, oneLogin)}
          onClose={list.stopComparing}
        />
      )}
      {removing && (
        <Confirm
          title={agentKeys.remove(removing.name)}
          confirmLabel={agentKeys.remove(removing.name)}
          danger
          onConfirm={() => list.press("remove", removing)}
          onClose={() => setRemoving(null)}
        >
          {pairingWords.removing}
        </Confirm>
      )}
    </>
  );
}

function ComputerCell({ computer: c, open, onToggle }: { computer: Computer; open: boolean; onToggle: () => void }) {
  return (
    <button type="button" className="set-cell set-open" aria-expanded={open} onClick={onToggle}>
      <span className="set-tx">
        <span className="set-ink">{c.name}</span>
        <small>{agentKeys.states[c.row.state as keyof typeof agentKeys.states]}</small>
        {c.warn !== "no" && <small className="set-req-warn">{warning(c).title(c.name)}</small>}
      </span>
      <span className="set-chev" aria-hidden="true">
        <Icon name="chev" size={18} />
      </span>
    </button>
  );
}

const warning = (c: Computer) => (c.warn === "yes" ? agentKeys.admin : agentKeys.unknown);

/** What the person should know before pressing a button of it. */
function ComputerNotes({ computer: c }: { computer: Computer }) {
  return (
    <>
      {c.warn !== "no" && <p className="set-hint">{warning(c).text}</p>}
      {c.why && <p className="set-hint">{c.why === "update" ? pairingWords.update : pairingWords.unchecked}</p>}
      {c.pair && c.pin && !c.fits && <p className="set-hint">{pairingWords.newHelper(c.name)}</p>}
    </>
  );
}
