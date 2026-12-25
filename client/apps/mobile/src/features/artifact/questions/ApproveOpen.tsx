import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { approvedLine, openProposals, queueApprovals, queueRecommended, undoableApprovals, undoApprovals } from "@cadenza/app-state";
import { MONO, useTheme } from "../../../theme";
import { LinkButton } from "../../../ui/LinkButton";
import { LiveText } from "../../../ui/spoken";
import { useSettled } from "../useSettled";
import type { Questions } from "./useQuestions";

/** The buttons that fill the queue: how many proposals one would approve, how many it did that can be undone, and what they do. */
export function useApprovals({ asked, store, canQueue }: Pick<Questions, "asked" | "store" | "canQueue">, visible: boolean) {
  const [ids, setIds] = useState<readonly string[]>([]);
  // The list stays mounted when it closes, and Undo ends then: what you approve yourself afterwards isn't its to take out.
  if (!visible && ids.length) setIds([]);
  const open = canQueue ? openProposals(asked, store.read).length : 0;
  // Every press counts, also one that brings the same ids back.
  const [presses, setPresses] = useState(0);
  const settled = useSettled(String(presses));
  const pressed = () => setPresses((n) => n + 1);
  return {
    // One proposal is approved at the question itself.
    open: open > 1 ? open : 0,
    approved: undoableApprovals(asked, ids, store.read).length,
    /** After a press another button may have come under the finger: a double tap must not press that too. */
    fresh: presses > 0 && !settled,
    recommend: () => {
      queueRecommended(store, asked);
      pressed();
    },
    approve: () => {
      setIds([...ids, ...queueApprovals(store, asked)]);
      pressed();
    },
    undo: () => {
      undoApprovals(store, asked, ids);
      setIds([]);
      pressed();
    },
  };
}

/** What the button did, with Undo. In the sheet: a toast sits behind it. */
export function ApprovedLine({ count, onUndo }: { count: number; onUndo: () => void }) {
  const { colors } = useTheme();
  return (
    <View testID="approved-line" style={styles.row}>
      <LiveText style={[styles.text, { color: colors.text }]}>{approvedLine(count)}</LiveText>
      <LinkButton label="Undo" onPress={onUndo} />
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 12 },
  text: { flex: 1, fontFamily: MONO, fontSize: 15, lineHeight: 21 },
});
