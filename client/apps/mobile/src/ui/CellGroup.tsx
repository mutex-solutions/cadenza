import { Children, Fragment, isValidElement, type ReactNode } from "react";
import { StyleSheet, View, type StyleProp, type ViewStyle } from "react-native";
import { useTheme } from "../theme";

/**
 * A rounded group of cells (the mock's `.cell-g`): a sheet with 16 pt
 * corners and a hairline ring, a line between cells. Empty children (false,
 * null) are skipped, so a cell can be left out with `cond && <Cell …/>`.
 */
export function CellGroup(props: { children: ReactNode; style?: StyleProp<ViewStyle>; testID?: string }) {
  const { colors } = useTheme();
  const kids = Children.toArray(props.children).filter(isValidElement);
  return (
    <View testID={props.testID} style={[styles.group, { backgroundColor: colors.sheet, borderColor: colors.line }, props.style]}>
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
