import { useState } from "react";
import { sourceWords, leavingWords, type Source } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { AskSheet } from "../../ui/SettingSheet";
import { SettingRow } from "../../ui/SettingRow";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { View } from "react-native";
import { lostHere } from "../sources/waitingHere";

const W = S.phoneSettings;

type Leaving = "Signing out" | "Removing it";

/** The ways to leave a source: signing out (or in again), and removing it from this phone. Each asks first. */
export function LeaveRows({ source: s }: { source: Source }) {
  const { sources, nav, toast } = useShell();
  const name = sourceWords(sources.list, s);
  const signedIn = !!sources.conns[s.id]?.signedIn;
  const [asking, setAsking] = useState<Leaving>();
  /** What was written here and not sent, when the question was asked. */
  const [lost, setLost] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const opening = useOpeningTap(signedIn); // Sign out becomes Sign in
  const out = asking === "Signing out";

  /** Counts first: nothing is asked, or deleted, on a number that is not known yet. */
  const ask = async (doing: Leaving) => {
    setBusy(true);
    setError("");
    setLost(await lostHere(s.id, doing));
    setBusy(false);
    setAsking(doing);
  };
  /** Does it when no more waits than the question said; otherwise the question says so and stays. */
  const leave = async (doing: Leaving) => {
    setBusy(true);
    setError("");
    try {
      const waits = await lostHere(s.id, doing);
      if (waits && waits !== lost) {
        setLost(waits);
        return setError(leavingWords.changed);
      }
      await (doing === "Signing out" ? sources.signOut(s.id) : sources.remove(s.id));
      setAsking(undefined);
      toast(doing === "Signing out" ? W.signedOut : S.sources.removed);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const goes = out && s.removedElsewhere ? S.sources.signOutGoes(name) : "";
  const deletes = !!lost && (out || !!s.removedElsewhere);

  return (
    <>
      {s.removedElsewhere ? <Note>{S.sources.removedElsewhere}</Note> : null}
      <View {...opening}>
        <CellGroup>
          {signedIn ? (
            <SettingRow title={W.signOut} disabled={busy} onPress={() => void ask("Signing out")} testID="source-sign-out" />
          ) : (
            <SettingRow
              title={W.signIn}
              tone="add"
              onPress={() => nav({ type: "push", screen: { name: "add-source", url: s.url, trusted: true } })}
              testID="source-sign-in"
            />
          )}
          <SettingRow
            title={W.removeFromPhone}
            tone="danger"
            disabled={busy}
            onPress={() => void ask("Removing it")}
            testID="source-remove"
          />
        </CellGroup>
      </View>
      <AskSheet
        visible={!!asking}
        title={out ? S.sources.signOutQuestion(name) : S.sources.removeQuestion(name)}
        line={[lost, out ? goes : W.nothingChanges(name)].filter(Boolean).join(" ")}
        yes={deletes ? (out ? leavingWords.confirm : S.sources.deleteAndRemove) : out ? W.signOut : W.remove}
        no={out || deletes ? W.stay : W.keepIt}
        busy={busy}
        error={error}
        onYes={() => asking && void leave(asking)}
        onNo={() => setAsking(undefined)}
      />
    </>
  );
}
