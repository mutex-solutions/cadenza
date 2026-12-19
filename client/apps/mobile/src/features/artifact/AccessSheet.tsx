import { useEffect, useState } from "react";
import { StyleSheet, Text } from "react-native";
import type { ArtifactAccess, Machine } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Sheet } from "../../ui/Sheet";
import { CellGroup } from "../../ui/CellGroup";
import { SheetItem } from "../../ui/SheetItem";
import { MONO, useTheme } from "../../theme";

/** The rules for one artifact (spec permission.go Rule*), with Follow the level first (plan §5.7). */
const RULES = [
  { rule: "follow", label: "Follow the level", hint: "Settings → Access decides" },
  { rule: "owner", label: "Only you", hint: "No agent reads it through the level" },
  { rule: "agents", label: "All your agents", hint: "Every agent on every machine" },
] as const;

/** Who can read this: the rule, one machine, hide it from agents' lists, and the permissions given beyond it. */
export function AccessSheet(props: { id: string | null; onClose: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [access, setAccess] = useState<ArtifactAccess | null>(null);
  const [machines, setMachines] = useState<Machine[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!props.id) return;
    setAccess(null);
    const id = props.id;
    Promise.all([client.call("artifact-access", { params: { id } }), client.call("machines")]).then(
      ([a, m]) => {
        setAccess(a);
        setMachines(m.machines);
      },
      (err: unknown) => setError(errorText(err)),
    );
  }, [client, props.id]);

  async function set(rule: string, machine_id?: string, hidden = access?.hidden ?? false) {
    if (!props.id) return;
    try {
      await client.call("artifact-access-set", { params: { id: props.id }, body: { rule, machine_id, hidden } });
      setAccess((a) => a && { ...a, rule, machine_id, hidden });
      toast("Saved");
    } catch (err) {
      setError(errorText(err));
    }
  }

  const a = access;
  return (
    <Sheet visible={props.id !== null} title="Who can read this" onClose={props.onClose} testID="access-sheet">
      {error ? <Text style={[styles.note, { color: colors.danger }]}>{error}</Text> : null}
      {!a ? <Text style={[styles.note, { color: colors.muted }]}>Loading…</Text> : null}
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
      {a && a.grants.length ? (
        <Text style={[styles.note, { color: colors.muted }]}>
          Also readable by {a.grants.length} {a.grants.length === 1 ? "session or machine you allowed" : "sessions or machines you allowed"}
          .
        </Text>
      ) : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
