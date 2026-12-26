/**
 * Shown once per source over the library after the update that lets agents publish what they can open, with the switch
 * to stop it. It lies at the bottom, one source at a time, so the rows stay where they are.
 */
import { useCallback, useEffect, useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { agentPublishing, agentPublishWords as words, agentSwitchLabel } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { AgentPublishing } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { SwitchCell } from "../../ui/SwitchCell";
import { useAct } from "../sharing/useAct";

/** onHeight: how much of the list's end it covers, 0 once it is gone. */
export function AgentPublishNotices({ onHeight }: { onHeight?: (height: number) => void }) {
  const { sources } = useShell();
  const [waiting, setWaiting] = useState<readonly string[]>([]);
  const list = (sources.list ?? []).filter((s) => sources.conns?.[s.id]?.signedIn);
  const shown = list.find((s) => waiting.includes(s.id))?.id;
  const told = useCallback((id: string, has: boolean) => setWaiting((w) => [...w.filter((x) => x !== id), ...(has ? [id] : [])]), []);
  useEffect(() => {
    if (!shown) onHeight?.(0);
  }, [shown, onHeight]);
  useEffect(() => () => onHeight?.(0), [onHeight]);
  return list.map((s) => {
    const client = sources.conns[s.id]?.client;
    return client ? (
      <SourceNotice
        key={s.id}
        id={s.id}
        client={client}
        name={list.length > 1 ? s.name : undefined}
        shown={shown === s.id}
        told={told}
        onHeight={onHeight}
      />
    ) : null;
  });
}

interface SourceNoticeProps {
  id: string;
  client: Client;
  /** The source, when there are several. */
  name?: string;
  shown: boolean;
  /** Says whether this source has something to show. */
  told: (id: string, has: boolean) => void;
  onHeight?: (height: number) => void;
}

function SourceNotice({ id: source, client, name, shown, told, onHeight }: SourceNoticeProps) {
  const { colors } = useTheme();
  const [state, setState] = useState<AgentPublishing>();
  const act = useAct(() => undefined);
  useEffect(() => {
    let live = true;
    void agentPublishing(client).then((p) => live && setState(p));
    return () => void (live = false);
  }, [client]);
  const has = !!state?.notice;
  useEffect(() => {
    told(source, has);
    return () => told(source, false);
  }, [told, source, has]);
  if (!state?.notice || !shown) return null;
  const flip = async (id: string, agents_may_publish: boolean) => {
    if (!(await act.run(() => client.call("share-host-set", { params: { id }, body: { agents_may_publish } })))) return;
    setState((s) => s && { ...s, hosts: s.hosts.map((h) => (h.id === id ? { ...h, agents_may_publish } : h)) });
    void agentPublishing(client);
  };
  const seen = async () => {
    if (await act.run(() => client.call("agent-publishing-seen"))) setState(undefined);
  };
  return (
    <View
      testID="agent-publish-notice"
      onLayout={(e) => onHeight?.(e.nativeEvent.layout.height + EDGE)}
      style={[styles.box, { backgroundColor: colors.sheet, borderColor: colors.line }]}
    >
      {/* With large text it is taller than there is room for. */}
      <ScrollView contentContainerStyle={styles.inside}>
        <SectionLabel first>{name ? `${words.noticeTitle} · ${name}` : words.noticeTitle}</SectionLabel>
        <Note>{words.noticeBody}</Note>
        <View style={styles.gap} />
        <CellGroup>
          {state.hosts.map((h) => {
            const label = agentSwitchLabel(h);
            return (
              <SwitchCell
                key={h.id}
                title={label}
                value={h.agents_may_publish}
                disabled={act.busy}
                onChange={(on) => void flip(h.id, on)}
              />
            );
          })}
        </CellGroup>
        {act.error ? <Note tone="error">{act.error}</Note> : null}
        <View style={styles.gap} />
        <Button title={words.noticeOk} disabled={act.busy} onPress={() => void seen()} testID="agent-publish-ok" />
      </ScrollView>
    </View>
  );
}

const EDGE = 12;

const styles = StyleSheet.create({
  box: {
    position: "absolute",
    left: EDGE,
    right: EDGE,
    bottom: EDGE,
    maxHeight: "75%",
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 16,
    shadowColor: "#000",
    shadowOpacity: 0.18,
    shadowRadius: 20,
    shadowOffset: { width: 0, height: 8 },
    elevation: 6,
  },
  inside: { paddingHorizontal: 14, paddingBottom: 14 },
  gap: { height: 10 },
});
