import * as Clipboard from "expo-clipboard";
import { StyleSheet, View } from "react-native";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import type { SessionState } from "../../lib/notes/sessionState";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { LinkButton } from "../../ui/LinkButton";

interface Props {
  state?: SessionState;
  problem: string;
  discard: () => void;
  save: () => void;
}

/** Only an explicit Save can send refused words again. */
export function NoteProblem({ state, problem, discard, save }: Props) {
  const { toast } = useShell();
  const waiting = state?.owner && !state.closed && state.status === "onPhone" && !problem;
  return (
    <>
      {state?.error || problem ? (
        <View style={styles.problem}>
          <Note tone={waiting ? "done" : "error"} testID="note-error">
            {state?.closed ? state.error : problem || state?.error}
          </Note>
        </View>
      ) : null}
      {state?.closed && state.status !== "saved" ? (
        <View style={styles.problem}>
          <View style={styles.actions}>
            <Button size="small" grow title="Discard" onPress={discard} />
            <Button
              size="small"
              grow
              kind="primary"
              title="Copy"
              onPress={() => void Clipboard.setStringAsync(state.text.body).then(() => toast(S.toast.copied))}
            />
          </View>
          <LinkButton label="Save" onPress={save} />
        </View>
      ) : null}
    </>
  );
}

const styles = StyleSheet.create({
  actions: { flexDirection: "row", flexWrap: "wrap", gap: 10 },
  problem: { width: "100%", maxWidth: 720, alignSelf: "center", paddingHorizontal: 16, paddingBottom: 6 },
});
