import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { sessionLabel } from "@cadenza/app-state";
import type { ArtifactAccess, Grant, Machine, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Sheet } from "../../ui/Sheet";
import { CellGroup } from "../../ui/CellGroup";
import { SheetItem } from "../../ui/SheetItem";
import { Cell } from "../../ui/Cell";
import { LinkButton } from "../../ui/LinkButton";
import { SectionLabel } from "../../ui/SectionLabel";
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
  const [sessions, setSessions] = useState<Session[]>([]);
  const [giving, setGiving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!props.id) return;
    setAccess(null);
    const id = props.id;
    Promise.all([
      client.call("artifact-access", { params: { id } }),
      client.call("machines"),
      client.call("sessions").catch(() => null),
    ]).then(
      ([a, m, s]) => {
        setAccess(a);
        setMachines(m.machines);
        setSessions(s?.sessions ?? []);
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

  const reload = async () => {
    if (props.id) setAccess(await client.call("artifact-access", { params: { id: props.id } }));
  };
  async function grant(scope: "machine" | "session", subject_id: string, name: string) {
    if (!props.id) return;
    try {
      await client.call("grant-add", { body: { artifact_id: props.id, scope, subject_id } });
      setGiving(false);
      toast(`${name} can read this`);
      await reload();
    } catch (err) {
      setError(errorText(err));
    }
  }
  async function revoke(g: Grant, name: string) {
    try {
      await client.call("grant-remove", { params: { id: g.id } });
      toast(`${name} can't read this now`, () => void grant(g.scope === "machine" ? "machine" : "session", g.subject_id, name));
      await reload();
    } catch (err) {
      setError(errorText(err));
    }
  }
  const nameOf = (g: { scope: string; subject_id: string }) => {
    if (g.scope === "machine") return `Agents on ${machines.find((m) => m.id === g.subject_id)?.name ?? "a machine"}`;
    const x = sessions.find((s) => s.id === g.subject_id);
    return x ? sessionLabel(x) : "A session";
  };

  const a = access;
  const others = a
    ? [
        ...machines
          .filter((m) => !a.grants.some((g) => g.scope === "machine" && g.subject_id === m.id))
          .map((m) => ({ scope: "machine" as const, id: m.id, name: `All on ${m.name}` })),
        ...sessions
          .filter((x) => !a.grants.some((g) => g.scope === "session" && g.subject_id === x.id))
          .map((x) => ({ scope: "session" as const, id: x.id, name: sessionLabel(x) })),
      ]
    : [];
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
      {a ? (
        <>
          <SectionLabel inSheet>Also allowed</SectionLabel>
          <CellGroup testID="also-allowed">
            {a.grants.length ? (
              a.grants.map((g) => (
                <Cell
                  key={g.id}
                  icon={g.scope === "machine" ? "server" : "key"}
                  title={nameOf(g)}
                  sub={g.scope === "machine" ? "Any session on that machine" : "This session"}
                  right={
                    <LinkButton
                      label="Remove"
                      danger
                      accessibilityLabel={`Remove ${nameOf(g)}`}
                      onPress={() => void revoke(g, nameOf(g))}
                    />
                  }
                />
              ))
            ) : (
              <Cell title="Nobody yet" />
            )}
            <Cell icon="plus" tone="add" title="Give access" onPress={() => setGiving((v) => !v)} testID="give-access" />
          </CellGroup>
          {giving ? (
            <CellGroup testID="give-list">
              {others.length ? (
                others.map((o) => (
                  <SheetItem
                    key={`${o.scope}/${o.id}`}
                    icon={o.scope === "machine" ? "server" : "key"}
                    label={o.name}
                    onPress={() => void grant(o.scope, o.id, o.name)}
                  />
                ))
              ) : (
                <Cell title="Every machine and session can already read it" />
              )}
            </CellGroup>
          ) : null}
          <Text style={[styles.note, { color: colors.muted }]}>
            Access covers future versions too. Removing it stops new reads right away; copies an agent already downloaded stay on its
            machine.
          </Text>
        </>
      ) : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
