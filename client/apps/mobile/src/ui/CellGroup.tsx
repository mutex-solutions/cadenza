import { Children, Fragment, isValidElement, type ReactNode } from "react";
import { StyleSheet, View, type StyleProp, type ViewStyle } from "react-native";
import { useTheme } from "../theme";
import { useOpeningTap } from "./useOpeningTap";

/**
 * A rounded group of cells with a line between them. Empty children (false,
 * null) are skipped, so a cell can be left out with `cond && <Cell …/>`.
 * When a cell goes, the next one moves up under the finger: a double tap on its button doesn't press that one's too.
 */
export function CellGroup(props: { children: ReactNode; style?: StyleProp<ViewStyle>; testID?: string }) {
  const { colors } = useTheme();
  const kids = Children.toArray(props.children).filter(isValidElement);
  const opening = useOpeningTap(kids.map((k) => k.key).join());
  return (
    <View
      {...opening}
      testID={props.testID}
      style={[styles.group, { backgroundColor: colors.sheet, borderColor: colors.line }, props.style]}
    >
      {kids.map((k, i) => (
        <Fragment key={k.key ?? i}>
          {i > 0 ? <View style={[styles.line, { backgroundColor: colors.line }]} /> : null}
          {k}
        </Fragment>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  group: { borderRadius: 16, borderWidth: 1, overflow: "hidden" },
  line: { height: 1 },
});
