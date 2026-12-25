import { useCallback, useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { newestOnly, settingsEvent } from "@cadenza/app-state";
import type { ArtifactAccess, Machine, Session } from "@cadenza/app-transport/api";
import { useLibrary, useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Sheet } from "../../ui/Sheet";
import { CellGroup } from "../../ui/CellGroup";
import { SheetItem } from "../../ui/SheetItem";
import { useSourceChanges } from "../sources/useSourceChanges";
import { AlsoLinks } from "../sharing/AlsoLinks";
import { MONO, useTheme } from "../../theme";
import { AccessGrants, type AccessOf } from "./AccessGrants";

/** The rules for one artifact (spec permission.go Rule*), with Follow the level first. */
const RULES = [
  { rule: "follow", label: "Follow the level", hint: "Settings → Access decides" },
  { rule: "owner", label: "Only you", hint: "No agent reads it through the level" },
  { rule: "agents", label: "All your agents", hint: "Every agent on every CLI" },
] as const;

/** Who can read or edit this artifact: its rule, and the permissions given beyond it. */
export function AccessSheet(props: { id: string | null; artifact?: AccessOf; onClose: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [access, setAccess] = useState<ArtifactAccess | null>(null);
  const [machines, setMachines] = useState<Machine[]>([]);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [level, setLevel] = useState<number>();
  const row = useLibrary()
    .libs.flatMap((l) => l.items)
    .find((x) => x.id === props.id);
  const [error, setError] = useState("");

  const [ask] = useState(newestOnly);
  /** Reads who can read it. An answer or failure that a newer read has overtaken is dropped. */
  const read = useCallback(
    async (id: string): Promise<ArtifactAccess | undefined> => {
      const newest = ask();
      try {
        const [a, m, s, l] = await Promise.all([
          client.call("artifact-access", { params: { id } }),
          client.call("machines"),
          client.call("sessions").catch(() => null),
          client.call("access").catch(() => null),
        ]);
        if (!newest()) return undefined;
        setAccess(a);
        setMachines(m.machines);
        setSessions(s?.sessions ?? []);
        setLevel(l?.level);
        return a;
      } catch (err) {
        if (newest()) throw err;
      }
    },
    [client, ask],
  );
  useEffect(() => {
    if (!props.id) return;
    setAccess(null);
    setError("");
    read(props.id).catch((err: unknown) => setError(errorText(err)));
  }, [read, props.id]);
  useSourceChanges(settingsEvent, () => {
    // What shows stays when this fails: nobody asked for it.
    if (props.id) read(props.id).catch(() => undefined);
  });

  async function set(rule: string, machine_id?: string, hidden = access?.hidden ?? false) {
    if (!props.id) return;
    try {
      await client.call("artifact-access-set", { params: { id: props.id }, body: { rule, machine_id, hidden } });
      ask(); // a read asked for before this must not bring the old rule back
      setAccess((a) => a && { ...a, rule, machine_id, hidden });
      toast("Saved");
    } catch (err) {
      setError(errorText(err));
    }
  }

  const reload = async (): Promise<ArtifactAccess> => {
    const id = props.id ?? "";
    return (await read(id)) ?? client.call("artifact-access", { params: { id } });
  };
  const a = access;
  return (
    <Sheet visible={props.id !== null} title="Who can read this" onClose={props.onClose} testID="access-sheet">
      {error ? <Text style={[styles.note, { color: colors.danger }]}>{error}</Text> : null}
      {!a && !error ? <Text style={[styles.note, { color: colors.muted }]}>Loading…</Text> : null}
      {a ? <AlsoLinks about="artifact" client={client} /> : null}
      {a ? (
        <CellGroup>
          {RULES.map((r) => (
            <SheetItem
              key={r.rule}
              kind="radio"
              label={r.label}
              hint={r.hint}
              checked={a.rule === r.rule}
              onPress={() => void set(r.rule)}
            />
          ))}
          {machines.map((m) => (
            <SheetItem
              key={m.id}
              kind="radio"
              label={`Agents on ${m.name}`}
              checked={a.rule === "machine" && a.machine_id === m.id}
              onPress={() => void set("machine", m.id)}
            />
          ))}
        </CellGroup>
      ) : null}
      {a ? (
        <CellGroup>
          <SheetItem
            kind="switch"
            label="Hide from agents' lists"
            checked={a.hidden}
            onPress={() => void set(a.rule, a.machine_id, !a.hidden)}
          />
        </CellGroup>
      ) : null}
      {a ? (
        <AccessGrants
          access={a}
          names={{ machines, sessions }}
          level={level}
          artifact={props.artifact ?? row ?? {}}
          reload={reload}
          onError={setError}
        />
      ) : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
