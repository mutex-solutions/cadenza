/** The copies a source holds, each with Unpublish or Take back: the way to take one down once its original is deleted and has no Share left. */
import { useState } from "react";
import { copyWhere, removeCopyAsk } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { useAct } from "../sharing/useAct";

const undo = (c: SentCopy) => (c.audience === "public" ? "Unpublish" : "Take back");

export function HostCopies({ host, onChanged }: { host: ShareHost; onChanged: () => void }) {
  const { client } = useApp();
  const act = useAct(onChanged);
  const [open, setOpen] = useState(false);
  // The sheet asks in place: a second sheet would open over it.
  const [asking, setAsking] = useState<SentCopy>();
  if (host.copies.length === 0) return null;
  const close = () => {
    setAsking(undefined);
    setOpen(false);
  };
  const remove = async (c: SentCopy) => {
    if (await act.run(() => client.call("copy-remove", { params: { id: c.id } }))) setAsking(undefined);
  };
  return (
    <>
      <Cell title="Copies" chevron accessibilityLabel={`Copies on ${host.name}`} onPress={() => setOpen(true)} />
      <Sheet
        visible={open}
        title={asking ? (asking.audience === "public" ? "Unpublish this page?" : "Take this copy back?") : `Copies on ${host.name}`}
        onClose={close}
        step={asking?.id}
        testID="host-copies-sheet"
      >
        {asking ? (
          <>
            <Note>{removeCopyAsk(asking, host.name, host.disconnected)}</Note>
            <Button title={undo(asking)} kind="danger" busy={act.busy} onPress={() => void remove(asking)} testID="host-copy-remove" />
            <Button title="Keep it" disabled={act.busy} onPress={() => setAsking(undefined)} />
          </>
        ) : (
          <CellGroup>
            {host.copies.map((c) => (
              <Cell
                key={c.id}
                title={c.title}
                sub={c.audience === "public" && c.link ? c.link : copyWhere(c)}
                right={<LinkButton label={undo(c)} danger accessibilityLabel={`${undo(c)}: ${c.title}`} onPress={() => setAsking(c)} />}
              />
            ))}
          </CellGroup>
        )}
        {act.error ? <Note tone="error">{act.error}</Note> : null}
      </Sheet>
    </>
  );
}
