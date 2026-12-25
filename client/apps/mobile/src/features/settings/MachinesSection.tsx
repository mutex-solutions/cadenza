import { useCallback, useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { newestOnly, repoName, sessionLine, sessionName, settingsEvent, shortPath } from "@cadenza/app-state";
import type { Machine, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { useSourceChanges } from "../sources/useSourceChanges";
import { PairSheet } from "./PairSheet";
import { useLoadError } from "./settingsErrors";

/** A machine counts as online when it checked in within this long. */
const ONLINE_MS = 5 * 60_000;

/**
 * A machine's line: "3 sessions · online" or "2 sessions · offline, seen 18m ago".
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

/** A session's second line: its CLI, the project it works in and when it was last active. */
function sessionSub(x: Session, now: number): string {
  const where = x.repo ? repoName(x.repo) : shortPath(x.cwd ?? "");
  return [x.machine, where, sessionLine(x, now)].filter(Boolean).join(" · ");
}

/** Settings → Clients → CLIs: each paired CLI (tap one to remove it), its agent sessions, and Pair a CLI. */
export function MachinesSection(props: { source: string }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [machines, setMachines] = useState<Machine[] | null>(null);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [loadError, setLoadError] = useState("");
  const [pairing, setPairing] = useState(false);
  const [error, setError] = useState("");
  const [menu, setMenu] = useState<Machine | null>(null);
  const [removing, setRemoving] = useState<Machine | null>(null);
  const [busy, setBusy] = useState(false);
  const [removeError, setRemoveError] = useState("");
  const ownError = useLoadError("machines", loadError);

  const [ask] = useState(newestOnly);
  const load = useCallback(() => {
    const newest = ask();
    client.call("machines").then(
      (r) => {
        if (!newest()) return;
        setMachines(r.machines);
        setLoadError("");
      },
      (e: unknown) => newest() && setLoadError(errorText(e)),
    );
    client.call("sessions").then(
      (r) => newest() && setSessions(r?.sessions ?? []),
      () => undefined,
    );
  }, [client, ask]);
  useEffect(load, [load]);
  useSourceChanges(settingsEvent, load);

  const nameOf = (x: Session) => sessionName({ machines: [], sessions }, x.id);

  async function revoke(x: Session) {
    setError("");
    try {
      await client.call("session-revoke", { params: { id: x.id } });
      toast(`${nameOf(x)} can't read anything now`);
      load();
    } catch (e) {
      setError(errorText(e));
    }
  }

  async function remove(m: Machine) {
    setBusy(true);
    setRemoveError("");
    try {
      await client.call("machine-remove", { params: { id: m.id } });
      setRemoving(null);
      toast(`Removed ${m.name}. Its agents lost access to everything you shared`);
      load();
    } catch (e) {
      setRemoveError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  if (!machines) return ownError ? <Note tone="error">{ownError}</Note> : null;
  const now = Date.now();
  return (
    <View>
      <SectionLabel sub>CLIs</SectionLabel>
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
              chevron
              onPress={() => setMenu(m)}
              testID={`machine-${m.id}`}
            />
          );
        })}
        <Cell icon="plus" tone="add" title="Pair a CLI" onPress={() => setPairing(true)} testID="pair-machine" />
      </CellGroup>
      {machines.length ? null : (
        <Note>No CLI is paired with {props.source}. Run cadenza login on the computer where your agents work, then press Pair a CLI.</Note>
      )}
      {sessions.length ? (
        <>
          <SectionLabel sub>Agent sessions</SectionLabel>
          <CellGroup testID="sessions">
            {sessions.map((x) => (
              <Cell
                key={x.id}
                title={nameOf(x)}
                sub={sessionSub(x, now)}
                right={<LinkButton label="Revoke" danger accessibilityLabel={`Revoke ${nameOf(x)}`} onPress={() => void revoke(x)} />}
              />
            ))}
          </CellGroup>
          {!pairing && error ? <Note tone="error">{error}</Note> : null}
        </>
      ) : null}
      <Sheet visible={menu !== null} title={menu?.name ?? ""} onClose={() => setMenu(null)} testID="machine-menu">
        <CellGroup>
          <SheetItem
            icon="x"
            danger
            label="Remove"
            hint="Its keys stop working at once"
            testID="machine-remove"
            onPress={() => {
              setRemoveError("");
              setRemoving(menu);
              setMenu(null);
            }}
          />
        </CellGroup>
      </Sheet>
      <ConfirmSheet
        visible={removing !== null}
        title={`Remove ${removing?.name ?? ""}?`}
        message="Its keys stop working at once, its agents lose access to everything you shared and its open requests close. What it showed stays."
        confirmLabel="Remove"
        cancelLabel="Keep it"
        danger
        busy={busy}
        error={removeError}
        onConfirm={() => removing && void remove(removing)}
        onCancel={() => setRemoving(null)}
      />
      <PairSheet visible={pairing} onClose={() => setPairing(false)} onPaired={load} />
    </View>
  );
}

const styles = StyleSheet.create({
  dot: { width: 14, height: 14, borderRadius: 7, borderWidth: 3 },
});
