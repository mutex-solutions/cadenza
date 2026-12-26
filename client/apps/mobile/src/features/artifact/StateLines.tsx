import { StyleSheet } from "react-native";
import { archivedLine, statusLabel } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { ArchivedLine } from "../../ui/ArchivedLine";
import { Text } from "../../ui/Text";

/**
 * Under an artifact's title: what you decided, whether it is archived or unpublished, and how the agent finished.
 * Without onRestore it is somebody else's: whether they archived or unpublished it is theirs to know.
 */
export function StateLines(props: { view: ThreadView; onRestore?: () => void }) {
  const { colors } = useTheme();
  const { thread: t, archived_by: by } = props.view;
  const { onRestore } = props;
  return (
    <>
      {t.status === "approved" || t.status === "changes_requested" ? (
        <Text style={[styles.state, { color: t.status === "approved" ? colors.good : colors.text2 }]}>{statusLabel(t.status)}</Text>
      ) : null}
      {t.status === "archived" && onRestore ? (
        <ArchivedLine
          text={by ? archivedLine(by) : S.toast.archived}
          title={t.title || "Untitled"}
          onRestore={onRestore}
          testID="artifact-archived"
        />
      ) : null}
      {t.unpublished && onRestore ? (
        <Text testID="artifact-unpublished" style={[styles.state, { color: colors.text2 }]}>
          Unpublished. Agents you allowed see nothing until you publish again.
        </Text>
      ) : null}
      {t.summary ? (
        <Text testID="artifact-summary" style={[styles.meta, { color: colors.text2 }]}>
          Finished: {t.summary}
        </Text>
      ) : null}
    </>
  );
}

const styles = StyleSheet.create({
  state: { fontFamily: MONO, fontSize: 13, fontWeight: "600", marginTop: 10 },
  meta: { fontFamily: MONO, fontSize: 13, lineHeight: 23, marginTop: 4 },
});
