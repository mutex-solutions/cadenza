import { useCallback, useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { agentLinkLine, agentLinks, agentPublishWords as words, removeAgentLinkAsk } from "@cadenza/app-state";
import type { Machine, SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SettingRow } from "../../ui/SettingRow";
import { SettingSheet } from "../../ui/SettingSheet";
import { Text } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";
import { useAct } from "../sharing/useAct";

const W = S.phoneSettings;

/**
 * Sharing → Agent links: every public page an agent published, who made it and where, each with Unpublish. Null where the
 * server doesn't list them: a group draws no line for what isn't there.
 */
export function useAgentLinks(listed: boolean, hosts: ShareHost[] | undefined, onChanged: () => void) {
  const { client } = useApp();
  const [links, setLinks] = useState<SentCopy[]>();
  const [machines, setMachines] = useState<Machine[]>([]);
  const [failed, setFailed] = useState("");
  const [open, setOpen] = useState(false);
  // The sheet asks in place: a second sheet would open over it.
  const [asking, setAsking] = useState<SentCopy>();
  const load = useCallback(() => {
    if (!listed) return;
    setFailed("");
    agentLinks(client).then(setLinks, (e: unknown) => setFailed(errorText(e)));
  }, [client, listed]);
  // The hosts are read again after a change anywhere on the page, such as a link removed under its place.
  useEffect(load, [load, hosts]);
  useEffect(() => {
    if (!listed) return;
    client.call("machines").then(
      (r) => setMachines(r?.machines ?? []),
      () => undefined,
    );
  }, [client, listed]);
  const act = useAct(() => {
    load();
    onChanged();
  });
  const remove = async (c: SentCopy) => {
    if (await act.run(() => client.call("copy-remove", { params: { id: c.id } }))) setAsking(undefined);
  };
  const close = () => {
    setAsking(undefined);
    setOpen(false);
  };
  if (!listed) return null;
  return (
    <>
      <SettingRow
        title={W.agentLinks}
        value={links && (links.length ? String(links.length) : W.none)}
        chevron
        onPress={() => setOpen(true)}
        testID="agent-links"
      />
      <SettingSheet
        visible={open}
        title={asking ? words.linkRemoveAsk : W.agentLinks}
        onClose={close}
        step={asking?.id}
        testID="agent-links-sheet"
      >
        {asking ? (
          <>
            <Note>{removeAgentLinkAsk(asking, hosts)}</Note>
            <Button title={words.linkRemove} kind="danger" busy={act.busy} onPress={() => void remove(asking)} testID="agent-link-remove" />
            <Button title={W.keepIt} disabled={act.busy} onPress={() => setAsking(undefined)} />
          </>
        ) : (
          <CellGroup>
            {links?.length === 0 ? <SettingRow title={W.none} /> : null}
            {links?.map((c) => (
              <AgentLink key={c.id} copy={c} machines={machines} onRemove={() => setAsking(c)} />
            ))}
          </CellGroup>
        )}
        {act.error || failed ? <Note tone="error">{act.error || failed}</Note> : null}
        {failed ? <LinkButton label="Try again" onPress={load} /> : null}
      </SettingSheet>
    </>
  );
}

/** One page: who made it and where it is, and Unpublish. */
function AgentLink({ copy: c, machines, onRemove }: { copy: SentCopy; machines: Machine[]; onRemove: () => void }) {
  const { colors } = useTheme();
  const large = useLargeText();
  return (
    <Cell
      title={c.title}
      sub={
        <>
          <Text style={[styles.sub, { color: colors.muted }]}>{agentLinkLine(c, machines)}</Text>
          {c.link ? (
            <Text numberOfLines={large ? undefined : 1} style={[styles.sub, { color: colors.muted }]}>
              {c.link.replace(/^https?:\/\//, "")}
            </Text>
          ) : null}
        </>
      }
      right={<LinkButton label={words.linkRemove} danger accessibilityLabel={`Unpublish ${c.title}`} onPress={onRemove} />}
    />
  );
}

const styles = StyleSheet.create({ sub: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginTop: 1 } });
