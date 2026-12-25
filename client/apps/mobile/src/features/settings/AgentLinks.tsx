/** Settings → Sharing: every public link an agent made, who made it and where, each with Remove link. */
import { useCallback, useEffect, useState } from "react";
import { agentLinkLine, agentLinks, agentPublishWords as words, removeAgentLinkAsk } from "@cadenza/app-state";
import type { Machine, SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { useAct } from "../sharing/useAct";

export function AgentLinks({ hosts, onChanged }: { hosts?: ShareHost[]; onChanged: () => void }) {
  const { client } = useApp();
  const [links, setLinks] = useState<SentCopy[]>();
  const [machines, setMachines] = useState<Machine[]>([]);
  const [failed, setFailed] = useState("");
  const [asking, setAsking] = useState<SentCopy | null>(null);
  const load = useCallback(() => {
    setFailed("");
    agentLinks(client).then(setLinks, (e: unknown) => setFailed(errorText(e)));
  }, [client]);
  // The hosts are read again after a change anywhere in Settings → Sharing, such as a link removed under its place.
  useEffect(load, [load, hosts]);
  useEffect(() => {
    client.call("machines").then(
      (r) => setMachines(r?.machines ?? []),
      () => undefined,
    );
  }, [client]);
  const act = useAct(() => {
    load();
    onChanged();
  });
  const remove = async () => {
    if (asking && (await act.run(() => client.call("copy-remove", { params: { id: asking.id } })))) setAsking(null);
  };
  return (
    <>
      <SectionLabel sub>{words.linksTitle}</SectionLabel>
      {links?.length === 0 ? <Note>{words.linksNone}</Note> : null}
      {links?.length ? (
        <CellGroup testID="agent-links">
          {links.map((c) => (
            <Cell
              key={c.id}
              title={c.title}
              sub={[agentLinkLine(c, machines), c.link].filter(Boolean).join("\n")}
              right={
                <LinkButton
                  label={words.linkRemove}
                  danger
                  accessibilityLabel={`Remove the link to ${c.title}`}
                  onPress={() => setAsking(c)}
                />
              }
            />
          ))}
        </CellGroup>
      ) : null}
      {failed ? (
        <>
          <Note tone="error">{failed}</Note>
          <LinkButton label="Try again" onPress={load} />
        </>
      ) : null}
      <ConfirmSheet
        visible={asking !== null}
        title={words.linkRemoveAsk}
        message={asking ? removeAgentLinkAsk(asking, hosts) : ""}
        confirmLabel={words.linkRemove}
        cancelLabel="Keep it"
        danger
        busy={act.busy}
        error={act.error}
        onConfirm={() => void remove()}
        onCancel={() => setAsking(null)}
      />
    </>
  );
}
