import { StyleSheet } from "react-native";
import type { LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { boxName } from "./boxName";
import { MoreLine } from "./MoreLine";
import { OlderLine } from "./OlderLine";
import { RowHeading } from "./RowHeading";

/** What a tap on a heading, the Older sessions line or a "Show 5 more" line does. */
export interface BoxActions {
  signIn: (sourceId: string) => void;
  /** Folds or opens a group by hand. */
  fold: (key: string) => void;
  /** Opens or closes an old session, or the Older sessions line. */
  toggle: (sourceId: string, box: string) => void;
  more: (sourceId: string, box: string) => void;
  fewer: (sourceId: string, box: string) => void;
  /** Turns the filter Needs you on. */
  all: () => void;
}

/** Every line of the library that isn't an artifact. */
export function BoxRow(props: {
  row: Exclude<LibraryRow, { kind: "item" }>;
  rows: readonly LibraryRow[];
  index: number;
  actions: BoxActions;
  /** A search or a filter shows every match: nothing folds there. */
  foldable: boolean;
}) {
  const { row: r, actions } = props;
  if (r.kind === "more") {
    return (
      <MoreLine
        row={r}
        where={boxName(props.rows, props.index)}
        onMore={() => actions.more(r.sourceId, r.box)}
        onFewer={() => actions.fewer(r.sourceId, r.box)}
        onAll={actions.all}
      />
    );
  }
  if (r.kind === "older") return <OlderLine row={r} onToggle={() => actions.toggle(r.sourceId, r.box)} />;
  if (r.kind === "newer") return <NewerServer />;
  let onFold: (() => void) | undefined;
  if (r.kind === "group" && props.foldable) onFold = () => actions.fold(r.key);
  if (r.kind === "session" && r.open !== undefined) onFold = () => actions.toggle(r.sourceId, r.box);
  return <RowHeading row={r} onSignIn={actions.signIn} onFold={onFold} />;
}

/** Stands where the rows of a server would that doesn't know the filter. */
function NewerServer() {
  const { colors } = useTheme();
  return <Text style={[styles.newer, { color: colors.muted }]}>{S.libraryLater.newerServer}</Text>;
}

const styles = StyleSheet.create({
  newer: { fontFamily: MONO, fontSize: 13, lineHeight: 20, paddingHorizontal: 16 },
});
