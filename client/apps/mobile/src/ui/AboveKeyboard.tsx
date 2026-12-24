import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { useKeyboardCover } from "./useKeyboardHeight";

/** A screen that ends where the keyboard starts: the window keeps its size, so what is behind the keyboard could not be scrolled to. */
export function AboveKeyboard(props: { children: ReactNode }) {
  const cover = useKeyboardCover();
  return (
    <View testID="above-keyboard" style={[styles.fill, { paddingBottom: cover }]}>
      {props.children}
    </View>
  );
}

const styles = StyleSheet.create({ fill: { flex: 1 } });
