/** Settings → Muted requests: the machines and sessions whose access requests are refused, with Unmute. */
import { useCallback, useEffect, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { muteName } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { Machine, Mute, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Message } from "../../ui/Message";

export function MutedRequestsSection(props: { title: string }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [mutes, setMutes] = useState<Mute[]>([]);
  const [machines, setMachines] = useState<Machine[]>([]);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const [mu, ma, se] = await Promise.all([client.call("mutes"), client.call("machines"), client.call("sessions")]);
      setMutes(mu.mutes);
      setMachines(ma.machines);
      setSessions(se.sessions);
      setError("");
    } catch (err) {
      setError(errorText(err));
    }
  }, [client]);

  useEffect(() => {
    void load();
  }, [load]);

  async function unmute(m: Mute) {
    const name = muteName(m, { titles: new Map(), machines, sessions });
    setBusy(true);
    setError("");
    try {
      await client.call("mute-remove", { params: { id: m.id } });
      toast(`${name} can ask again`);
      await load();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  if (mutes.length === 0) return error ? <Message kind="error">{error}</Message> : null;
  return (
    <View style={styles.wrap}>
      <Text accessibilityRole="header" style={[styles.h, { color: colors.text }]}>
        {props.title}
      </Text>
      {mutes.map((m) => {
        const name = muteName(m, { titles: new Map(), machines, sessions });
        return (
          <View key={m.id} style={styles.row}>
            <View style={styles.grow}>
              <Text style={[styles.name, { color: colors.text }]}>{name}</Text>
              <Text style={[styles.p, { color: colors.muted }]}>{S.settings.mutedHint}</Text>
            </View>
            <Button
              title={S.settings.unmute}
              accessibilityLabel={`${S.settings.unmute} ${name}`}
              disabled={busy}
              onPress={() => void unmute(m)}
              testID={`unmute-${m.id}`}
            />
          </View>
        );
      })}
      {error ? <Message kind="error">{error}</Message> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 8, marginTop: 12 },
  h: { fontFamily: MONO, fontSize: 16, fontWeight: "700" },
  p: { fontFamily: MONO, fontSize: 13 },
  name: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
  row: { flexDirection: "row", alignItems: "center", gap: 8 },
  grow: { flex: 1 },
});
