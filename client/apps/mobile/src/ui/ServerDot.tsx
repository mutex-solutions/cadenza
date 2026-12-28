import { StyleSheet, View } from "react-native";
import { useTheme } from "../theme";

/** Whether this phone is signed in to a server. The row's words say it too. */
export function ServerDot(props: { on: boolean }) {
  const { colors } = useTheme();
  return (
    <View
      style={[
        styles.dot,
        props.on
          ? { backgroundColor: colors.good, borderColor: colors.goodSoft }
          : { backgroundColor: colors.lineStrong, borderColor: colors.surface },
      ]}
    />
  );
}

const styles = StyleSheet.create({ dot: { width: 14, height: 14, borderRadius: 7, borderWidth: 3 } });
