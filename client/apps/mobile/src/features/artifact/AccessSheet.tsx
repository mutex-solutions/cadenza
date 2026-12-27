import { useCallback, useEffect, useRef, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { S } from "@cadenza/strings";
import { accessLine, publishedOrNot, settingsEvent } from "@cadenza/app-state";
import type { ArtifactAccess, Machine, Session } from "@cadenza/app-transport/api";
import { useLibrary, useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Sheet } from "../../ui/Sheet";
import { CellGroup } from "../../ui/CellGroup";
import { SheetItem } from "../../ui/SheetItem";
import { LiveText } from "../../ui/spoken";
import { useSourceChanges } from "../sources/useSourceChanges";
import { AlsoLinks } from "../sharing/AlsoLinks";
import { MONO, useTheme } from "../../theme";
import { AccessGrants, type AccessOf } from "./AccessGrants";

/** The rules for one artifact (spec permission.go Rule*), with Follow my access level first. */
const RULES = [
  // No sign: what it means changes with the level.
  { rule: "follow", icon: undefined, label: "Follow my access level", hint: "Set in Settings → Agent access" },
  { rule: "owner", icon: "me", label: "Only you", hint: "No agent reads it unless you allow it below" },
  { rule: "agents", icon: "agents", label: "All my agents", hint: "Every agent on every CLI" },
] as const;

/** Who can read or edit this artifact: its rule, and the permissions given beyond it. */
export function AccessSheet(props: { id: string | null; artifact?: AccessOf; onClose: () => void }) {
  const { colors } = useTheme();
  const { client, sync } = useApp();
  const { toast } = useShell();
  const [access, setAccess] = useState<ArtifactAccess | null>(null);
  const [machines, setMachines] = useState<Machine[]>([]);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [level, setLevel] = useState<number>();
  const row = useLibrary()
    .libs.flatMap((l) => l.items)
    .find((x) => x.id === props.id);
  const [error, setError] = useState("");
  const [loadError, setLoadError] = useState("");
  const turn = useRef(0);
  /** The saves of the artifact on screen: another artifact starts anew. */
  const saves = useRef({ last: 0 });

  const forget = useCallback(() => void turn.current++, []);

  /** Loads everything the sheet shows. An answer that a later load or another artifact overtook is not shown. */
  const load = useCallback(
    async (id: string): Promise<ArtifactAccess> => {
      const mine = ++turn.current;
      const [a, m, s, l] = await Promise.all([
        client.call("artifact-access", { params: { id } }),
        client.call("machines"),
        client.call("sessions").catch(() => null),
        client.call("access").catch(() => null),
      ]);
      if (mine !== turn.current) return a;
      setAccess(a);
      setMachines(m.machines);
      setSessions((old) => s?.sessions ?? old);
      setLevel(l?.level);
      return a;
    },
    [client],
  );

  useEffect(() => {
    if (!props.id) return undefined;
    const id = props.id;
    setAccess(null);
    setError("");
    setLoadError("");
    saves.current = { last: 0 };
    load(id).catch((err: unknown) => setLoadError(errorText(err)));
    // Another device or the setting changed who can read or edit; without an event the app was away and caught up.
    const stop = sync.onChange((e) => {
      if (!e || e.kind.startsWith("access.") || e.kind === "machine.changed" || publishedOrNot(e, id)) void load(id).catch(() => undefined);
    });
    return () => {
      forget();
      stop();
    };
  }, [load, forget, sync, props.id]);
  // Changes that may have been missed, and changes on another source's screens, bring a new read as well.
  useSourceChanges(settingsEvent, () => {
    if (props.id) load(props.id).catch(() => undefined);
  });

  async function set(rule: string, machine_id?: string, hidden = access?.hidden ?? false) {
    if (!props.id) return;
    const id = props.id;
    const here = saves.current;
    const mine = ++here.last;
    // Gone first, so the same error a second time is said again.
    setError("");
    try {
      await client.call("artifact-access-set", { params: { id }, body: { rule, machine_id, hidden } });
    } catch (err) {
      // Each save sends every setting, so only the last one's failure still counts, and only on its own artifact.
      if (here === saves.current && mine === here.last) setError(errorText(err));
      return;
    }
    toast("Saved");
    if (here !== saves.current) return;
    // Another rule changes who can edit too. Until that is known, nobody is named who may have lost it.
    setAccess((a) => a && { ...a, rule, machine_id, hidden, editors: a.editors?.filter((e) => e.by !== "setting") });
    await load(id).catch(() => undefined);
  }

  const reload = () => load(props.id ?? "");
  const a = access;
  const line = a && (props.artifact ?? row)?.kind === "canvas" ? accessLine(a) : "";
  const failed = error || (a ? "" : loadError);
  return (
    <Sheet visible={props.id !== null} title={S.menu.whoCanRead} onClose={props.onClose} testID="access-sheet">
      {failed ? <LiveText style={[styles.note, { color: colors.danger }]}>{failed}</LiveText> : null}
      {!a && !failed ? <Text style={[styles.note, { color: colors.muted }]}>Loading…</Text> : null}
      {a ? <AlsoLinks about="artifact" client={client} /> : null}
      {a ? (
        <CellGroup>
          {RULES.map((r) => (
            <SheetItem
              key={r.rule}
              kind="radio"
              icon={r.icon}
              label={r.label}
              hint={a.rule === r.rule && line && line !== r.label ? line : r.hint}
              checked={a.rule === r.rule}
              onPress={() => void set(r.rule)}
            />
          ))}
          {machines.map((m) => (
            <SheetItem
              key={m.id}
              kind="radio"
              icon="agents"
              label={`Agents on ${m.name}`}
              checked={a.rule === "machine" && a.machine_id === m.id}
              onPress={() => void set("machine", m.id)}
            />
          ))}
        </CellGroup>
      ) : null}
      {a ? (
        <CellGroup>
          {/* Hiding is for agents that can't read it: with All my agents none is left. */}
          <SheetItem
            kind="switch"
            label="Hide from agents"
            checked={a.hidden && a.rule !== "agents"}
            disabled={a.rule === "agents"}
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
