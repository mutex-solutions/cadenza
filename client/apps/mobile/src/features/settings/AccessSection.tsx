import { useEffect, useState } from "react";
import { View } from "react-native";
import { ACCESS_LEVELS, levelChangedMessage } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Button } from "../../ui/Button";
import { PermissionsSheet } from "./PermissionsSheet";
import { useLoadError } from "./settingsErrors";

/**
 * Settings → Access (the mock's radios): what agents can read without asking,
 * one of four levels. Changing it says so, with Undo.
 */
export function AccessSection(props: { title: string }) {
  const { client } = useApp();
  const { toast } = useShell();
  const [level, setLevel] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [reviewing, setReviewing] = useState(false);
  const ownError = useLoadError("access", loadError);

  useEffect(() => {
    client.call("access").then(
      (a) => {
        setLevel(a.level);
        setLoadError("");
      },
      (e: unknown) => setLoadError(errorText(e)),
    );
  }, [client]);

  async function pick(n: number, undoTo?: number) {
    setBusy(true);
    setError("");
    try {
      const was = level;
      setLevel((await client.call("access-level", { body: { level: n } })).level);
      if (undoTo === undefined && was !== null) toast(levelChangedMessage(n), () => void pick(was, was));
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
      <Button title="Review all permissions" onPress={() => setReviewing(true)} testID="review-permissions" />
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
      {error ? <Note tone="error">{error}</Note> : null}
      <PermissionsSheet visible={reviewing} onClose={() => setReviewing(false)} />
    </View>
  );
}
