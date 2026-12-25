/** Shown once per source at the top of the library after the update that lets agents publish what they can open, with the switch to stop it. */
import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { agentPublishing, agentPublishWords as words, agentSwitchLabel } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { AgentPublishing } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Switch } from "../../ui/Switch";
import { useAct } from "../sharing/useAct";

export function AgentPublishNotices() {
  const { sources } = useShell();
  const list = (sources.list ?? []).filter((s) => sources.conns?.[s.id]?.signedIn);
  return list.map((s) => {
    const client = sources.conns[s.id]?.client;
    return client ? <SourceNotice key={s.id} client={client} name={list.length > 1 ? s.name : undefined} /> : null;
  });
}

function SourceNotice({ client, name }: { client: Client; /** The source, when there are several. */ name?: string }) {
  const [state, setState] = useState<AgentPublishing>();
  const act = useAct(() => undefined);
  useEffect(() => {
    let live = true;
    void agentPublishing(client).then((p) => live && setState(p));
    return () => void (live = false);
  }, [client]);
  if (!state?.notice) return null;
  const flip = async (id: string, agents_may_publish: boolean) => {
    if (!(await act.run(() => client.call("share-host-set", { params: { id }, body: { agents_may_publish } })))) return;
    setState((s) => s && { ...s, hosts: s.hosts.map((h) => (h.id === id ? { ...h, agents_may_publish } : h)) });
    void agentPublishing(client);
  };
  const seen = async () => {
    if (await act.run(() => client.call("agent-publishing-seen"))) setState(undefined);
  };
  return (
    <View testID="agent-publish-notice" style={styles.box}>
      <SectionLabel>{name ? `${words.noticeTitle} · ${name}` : words.noticeTitle}</SectionLabel>
      <Note>{words.noticeBody}</Note>
      <View style={styles.gap} />
      <CellGroup>
        {state.hosts.map((h) => {
          const label = agentSwitchLabel(h);
          return (
            <Cell
              key={h.id}
              title={label}
              right={<Switch value={h.agents_may_publish} disabled={act.busy} label={label} onChange={(on) => void flip(h.id, on)} />}
            />
          );
        })}
      </CellGroup>
      {act.error ? <Note tone="error">{act.error}</Note> : null}
      <View style={styles.gap} />
      <Button title={words.noticeOk} disabled={act.busy} onPress={() => void seen()} testID="agent-publish-ok" />
    </View>
  );
}

const styles = StyleSheet.create({ box: { marginBottom: 16 }, gap: { height: 10 } });
