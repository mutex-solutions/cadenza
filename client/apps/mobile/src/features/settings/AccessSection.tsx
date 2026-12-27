import { useCallback, useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import {
  ACCESS_LEVELS,
  AGENTS_EDIT,
  agentsEditChangedMessage,
  agentsEditOf,
  agentsEditTitle,
  grantedArtifacts,
  levelChangedMessage,
  narrowingNote,
  newestOnly,
  settingsEvent,
} from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Button } from "../../ui/Button";
import { LinkButton } from "../../ui/LinkButton";
import { AlsoLinks } from "../sharing/AlsoLinks";
import { useSourceChanges } from "../sources/useSourceChanges";
import { PermissionsSheet } from "./PermissionsSheet";
import { useLoadError } from "./settingsErrors";

/** Settings → Access: what agents can read without asking, one of four levels. */
export function AccessSection(props: { title: string }) {
  const { client } = useApp();
  const { toast } = useShell();
  const [level, setLevel] = useState<number | null>(null);
  // Nothing on a server that doesn't know the choice: then it isn't shown.
  const [agentsEdit, setAgentsEdit] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [reviewing, setReviewing] = useState<"all" | "kept" | null>(null);
  const [kept, setKept] = useState<string | null>(null);
  const ownError = useLoadError("access", loadError);

  const [ask] = useState(newestOnly);
  const load = useCallback(() => {
    const newest = ask();
    client.call("access").then(
      (a) => {
        if (!newest()) return;
        setLevel(a.level);
        setAgentsEdit(agentsEditOf(a));
        setLoadError("");
      },
      (e: unknown) => newest() && setLoadError(errorText(e)),
    );
  }, [client, ask]);
  useEffect(load, [load]);
  useSourceChanges(settingsEvent, load);

  async function pick(n: number, undoTo?: number) {
    setBusy(true);
    setError("");
    try {
      const was = level;
      const picked = await client.call("access-level", { body: { level: n } });
      ask(); // a read asked for before this must not bring the old level back
      setLevel(picked.level);
      if (undoTo === undefined && was !== null) toast(levelChangedMessage(n), () => void pick(was, was));
      // Narrowing keeps what you allowed by hand: say how many stay readable.
      const grants = was !== null && n < was ? await client.call("grants").catch(() => null) : null;
      setKept(was !== null && grants ? narrowingNote(was, n, grantedArtifacts(grants.grants)) : null);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  async function pickEdit(value: string, undo = false) {
    setBusy(true);
    setError("");
    try {
      const was = agentsEdit;
      setAgentsEdit(agentsEditOf(await client.call("access-agents-edit", { body: { agents_edit: value } })));
      if (!undo && was) toast(agentsEditChangedMessage(value), () => void pickEdit(was, true));
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  if (level === null) return ownError ? <Note tone="error">{ownError}</Note> : null;
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <Button title="Review all access you gave" onPress={() => setReviewing("all")} testID="review-permissions" />
      <View style={{ height: 10 }} />
      <CellGroup testID="access-levels">
        {ACCESS_LEVELS.map((l) => (
          <Cell
            key={l.n}
            role="radio"
            title={`${l.n}. ${l.title}`}
            sub={l.help}
            checked={level === l.n}
            disabled={busy}
            onPress={() => level !== l.n && void pick(l.n)}
          />
        ))}
      </CellGroup>
      <Note>Agents always read what they made. Anything else needs your OK once.</Note>
      <AlsoLinks about="many" client={client} />
      {kept ? (
        <View style={styles.kept}>
          <Note tone="done">{kept}</Note>
          <LinkButton label="Review" onPress={() => setReviewing("kept")} testID="review-kept" />
        </View>
      ) : null}
      {agentsEdit ? (
        <>
          <SectionLabel>{agentsEditTitle}</SectionLabel>
          <CellGroup testID="agents-edit">
            {AGENTS_EDIT.map((c) => (
              <Cell
                key={c.value}
                role="radio"
                title={c.title}
                sub={c.help}
                checked={agentsEdit === c.value}
                disabled={busy}
                onPress={() => agentsEdit !== c.value && void pickEdit(c.value)}
              />
            ))}
          </CellGroup>
        </>
      ) : null}
      {error ? <Note tone="error">{error}</Note> : null}
      <PermissionsSheet
        visible={reviewing !== null}
        title={reviewing === "kept" ? "Still readable" : undefined}
        onClose={() => setReviewing(null)}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  kept: { flexDirection: "row", alignItems: "center", flexWrap: "wrap", gap: 6 },
});
