import { useEffect, useState } from "react";
import { copyWhere, removeCopyAsk } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { NameRow } from "../../ui/NameRow";
import { Note } from "../../ui/Note";
import { SettingSwitch } from "../../ui/SettingChoice";
import { SettingRow } from "../../ui/SettingRow";
import { SettingSheet } from "../../ui/SettingSheet";
import { useAct } from "../sharing/useAct";

const W = S.phoneSettings;
const undo = (c: SentCopy) => (c.audience === "public" ? "Unpublish" : "Take back");

/**
 * One server this source publishes to: its name here, the copies it holds, each with Unpublish or Take back, and Remove.
 * The way to take a copy down once its original is deleted and has no Share left.
 */
export function HostSheet(props: {
  /** Undefined: closed. */
  host: ShareHost | undefined;
  /** Whether agents may publish there, when the page doesn't ask it. */
  onAgents?: (on: boolean) => void;
  busy: boolean;
  error: string;
  onRename: (host: ShareHost, name: string) => void;
  onRemove: (host: ShareHost) => void;
  onChanged: () => void;
  onClose: () => void;
}) {
  const { client } = useApp();
  const act = useAct(props.onChanged);
  // The sheet asks in place: a second sheet would open over it.
  const [asking, setAsking] = useState<SentCopy>();
  const { host } = props;
  useEffect(() => setAsking(undefined), [host?.id]);
  const remove = async (c: SentCopy) => {
    if (await act.run(() => client.call("copy-remove", { params: { id: c.id } }))) setAsking(undefined);
  };
  const error = act.error || props.error;
  const title = asking ? (asking.audience === "public" ? "Unpublish this page?" : "Take this copy back?") : (host?.name ?? "");
  return (
    <SettingSheet visible={!!host} title={title} onClose={props.onClose} step={asking?.id} testID="host-sheet">
      {host && asking ? (
        <>
          <Note>{removeCopyAsk(asking, host.name, host.disconnected)}</Note>
          <Button title={undo(asking)} kind="danger" busy={act.busy} onPress={() => void remove(asking)} testID="host-copy-remove" />
          <Button title={W.keepIt} disabled={act.busy} onPress={() => setAsking(undefined)} />
        </>
      ) : host ? (
        <>
          <CellGroup>
            <NameRow key={host.id} name={host.name} onSave={(name) => props.onRename(host, name)} testID="host-name" />
            {props.onAgents ? (
              <SettingSwitch
                title={W.agentsPublish}
                value={host.agents_may_publish}
                disabled={props.busy}
                onChange={props.onAgents}
                testID="host-agents-publish"
              />
            ) : null}
          </CellGroup>
          {host.copies.length ? (
            <CellGroup testID="host-copies">
              {host.copies.map((c) => (
                <Cell
                  key={c.id}
                  title={c.title}
                  sub={c.audience === "public" && c.link ? c.link : copyWhere(c)}
                  right={<LinkButton label={undo(c)} danger accessibilityLabel={`${undo(c)}: ${c.title}`} onPress={() => setAsking(c)} />}
                />
              ))}
            </CellGroup>
          ) : null}
          <CellGroup>
            <SettingRow title={W.remove} tone="danger" disabled={props.busy} onPress={() => props.onRemove(host)} testID="host-remove" />
          </CellGroup>
        </>
      ) : null}
      {error ? <Note tone="error">{error}</Note> : null}
    </SettingSheet>
  );
}
