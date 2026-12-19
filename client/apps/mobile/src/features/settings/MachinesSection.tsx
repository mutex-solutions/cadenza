import { useCallback, useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { codeComplete, normalizeCode, sessionLabel, sessionLine } from "@cadenza/app-state";
import type { Machine, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Field } from "../../ui/Field";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { useLoadError } from "./settingsErrors";

/** A machine counts as online when it checked in within this long. */
const ONLINE_MS = 5 * 60_000;

/**
 * A machine's line, as the mock writes it: "3 sessions · online", or
 * "2 sessions · offline, seen 18m ago".
 * @internal Exported for its tests.
 */
export function machineSub(m: Machine, now: number): string {
  const n = `${m.sessions} ${m.sessions === 1 ? "session" : "sessions"}`;
  if (m.last_seen_at > 0 && now - m.last_seen_at < ONLINE_MS) return `${n} · online`;
  if (!m.last_seen_at) return `${n} · never seen`;
  const mins = Math.floor((now - m.last_seen_at) / 60_000);
  const ago = mins < 60 ? `${mins}m` : mins < 1440 ? `${Math.floor(mins / 60)}h` : `${Math.floor(mins / 1440)}d`;
  return `${n} · offline, seen ${ago} ago`;
}

/** Settings → Machines (the mock's list): each paired machine, online or when seen, and Pair a machine. */
export function MachinesSection(props: { title: string }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [machines, setMachines] = useState<Machine[] | null>(null);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [loadError, setLoadError] = useState("");
  const [pairing, setPairing] = useState(false);
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const ownError = useLoadError("machines", loadError);

  const load = useCallback(() => {
    client.call("machines").then(
      (r) => {
        setMachines(r.machines);
        setLoadError("");
      },
      (e: unknown) => setLoadError(errorText(e)),
    );
    client.call("sessions").then(
      (r) => setSessions(r?.sessions ?? []),
      () => undefined,
    );
  }, [client]);
  useEffect(load, [load]);

  async function approve() {
    setBusy(true);
    setError("");
    try {
      const out = await client.call("pair-approve", { body: { code: normalizeCode(code), name: name.trim() } });
      setPairing(false);
      setCode("");
      setName("");
      toast(`${out.name} is paired`);
      load();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  async function revoke(x: Session) {
    setError("");
    try {
      await client.call("session-revoke", { params: { id: x.id } });
      toast(`${sessionLabel(x)} can't read anything now`);
      load();
    } catch (e) {
      setError(errorText(e));
    }
  }

  if (!machines) return ownError ? <Note tone="error">{ownError}</Note> : null;
  const now = Date.now();
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <CellGroup testID="machines">
        {machines.map((m) => {
          const online = m.last_seen_at > 0 && now - m.last_seen_at < ONLINE_MS;
          return (
            <Cell
              key={m.id}
              left={
                <View
                  style={[
                    styles.dot,
                    online
                      ? { backgroundColor: colors.good, borderColor: colors.goodSoft }
                      : { backgroundColor: colors.lineStrong, borderColor: colors.surface },
                  ]}
                />
              }
              title={m.name}
              sub={machineSub(m, now)}
              // eslint-disable-next-line jsx-a11y/aria-role -- Cell's own prop: one element for screen readers, not an ARIA role.
              role="text"
              accessibilityLabel={`${m.name}, ${machineSub(m, now)}`}
            />
          );
        })}
        <Cell icon="plus" tone="add" title="Pair a machine" onPress={() => setPairing(true)} testID="pair-machine" />
      </CellGroup>
      {sessions.length ? (
        <>
          <SectionLabel>Agent sessions</SectionLabel>
          <CellGroup testID="sessions">
            {sessions.map((x) => (
              <Cell
                key={x.id}
                title={sessionLabel(x)}
                sub={`${x.machine} · ${sessionLine(x, now)}`}
                right={<LinkButton label="Revoke" danger accessibilityLabel={`Revoke ${sessionLabel(x)}`} onPress={() => void revoke(x)} />}
              />
            ))}
          </CellGroup>
          {!pairing && error ? <Note tone="error">{error}</Note> : null}
        </>
      ) : null}
      <Sheet visible={pairing} title="Pair a machine" onClose={() => setPairing(false)} testID="pair-sheet">
        <Text style={[styles.hint, { color: colors.text2 }]}>
          On the machine, run <Text style={styles.mono}>cadenza login</Text>. Enter the code it shows.
        </Text>
        <Field
          label="Code"
          value={code}
          onChangeText={setCode}
          autoCapitalize="characters"
          autoCorrect={false}
          placeholder="KQ7-4XM"
          testID="pair-code"
        />
        <Field label="Name (optional)" value={name} onChangeText={setName} autoCapitalize="none" autoCorrect={false} placeholder="vm0" />
        {error ? <Note tone="error">{error}</Note> : null}
        <Button
          title="Approve"
          kind="primary"
          disabled={!codeComplete(code)}
          busy={busy}
          onPress={() => void approve()}
          testID="pair-approve"
        />
      </Sheet>
    </View>
  );
}

const styles = StyleSheet.create({
  dot: { width: 14, height: 14, borderRadius: 7, borderWidth: 3 },
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  mono: { fontFamily: MONO, fontWeight: "600" },
});
