import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";

/**
 * Shows its children in the room of the tallest of `ghosts`: what can stand in this place, drawn but not seen. So nothing
 * below moves when one takes the place of another.
 */
export function KeepRoom(props: { ghosts: ReactNode[]; children: ReactNode; testID?: string }) {
  return (
    <View style={styles.room} testID={props.testID}>
      {props.ghosts.map((ghost, i) => (
        <View
          key={i}
          style={[styles.one, styles.unseen]}
          pointerEvents="none"
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
        >
          {ghost}
        </View>
      ))}
      <View style={styles.one}>{props.children}</View>
    </View>
  );
}

const styles = StyleSheet.create({
  room: { flexDirection: "row" },
  // Each as wide as the room and none taking any: they lie on each other, and the tallest makes the height.
  one: { width: "100%", marginRight: "-100%" },
  unseen: { opacity: 0 },
});
