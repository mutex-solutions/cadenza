/** Change, for a page that isn't made yet: where it lives and what holds for it. */
import type { PageChoices, PublishPlace, ShareRow } from "@cadenza/app-state";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { SectionLabel } from "../../ui/SectionLabel";
import { ConnectDest } from "./ConnectDest";
import { HostCanError } from "./HostCanError";
import { PageForm } from "./PageForm";
import { useHostCan } from "./useHostCan";

export function NewPageChoices(props: {
  choices: PageChoices;
  onChange: (choices: PageChoices) => void;
  places: PublishPlace[];
  connect: (ShareRow & { kind: "connect" })[];
  onConnected: () => void;
  onDone: () => void;
  pollMs: number;
  noSync: boolean;
}) {
  const { choices, onChange, places } = props;
  const host = useHostCan(choices.hostId);
  return (
    <>
      <PageForm
        value={choices}
        onChange={(v) => onChange({ ...choices, ...v, days: v.days ?? 0 })}
        canEnd={host.can?.setPages}
        syncLine="New versions go to the page on their own."
        noSync={props.noSync}
      />
      <HostCanError of={host} />
      <SectionLabel inSheet>Where the page lives</SectionLabel>
      <CellGroup testID="page-places">
        {places.map((p) => (
          <Cell
            key={p.hostId}
            role="radio"
            title={p.name}
            sub={p.address}
            checked={p.hostId === choices.hostId}
            onPress={() => onChange({ ...choices, hostId: p.hostId })}
          />
        ))}
      </CellGroup>
      {props.connect.map((r) => (
        <ConnectDest key={r.hosted ? "hosted" : "another"} row={r} onConnected={props.onConnected} pollMs={props.pollMs} />
      ))}
      <Button title="Done" kind="primary" onPress={props.onDone} testID="choices-done" />
    </>
  );
}
