import { useEffect, useRef } from "react";
import { Animated, Easing, Pressable, StyleSheet, View } from "react-native";
import { useTheme } from "../theme";

/**
 * The mock's switch (`.sw`): 51×31, a white knob that slides, the pencil when
 * on and a strong line when off. It reads as a switch with its label.
 */
export function Switch(props: { value: boolean; onChange: (on: boolean) => void; label: string; disabled?: boolean; testID?: string }) {
  const { colors } = useTheme();
  const x = useRef(new Animated.Value(props.value ? 1 : 0)).current;
  useEffect(() => {
    Animated.timing(x, {
      toValue: props.value ? 1 : 0,
      duration: 220,
      easing: Easing.out(Easing.back(1.4)),
      useNativeDriver: true,
    }).start();
  }, [props.value, x]);
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="switch"
      accessibilityLabel={props.label}
      accessibilityState={{ checked: props.value, disabled: !!props.disabled }}
      disabled={props.disabled}
      hitSlop={{ top: 7, bottom: 7, left: 4, right: 4 }}
      onPress={() => props.onChange(!props.value)}
      style={{ opacity: props.disabled ? 0.5 : 1 }}
    >
      <View style={[styles.track, { backgroundColor: props.value ? colors.accent : colors.lineStrong }]}>
        <Animated.View
          style={[styles.knob, { transform: [{ translateX: x.interpolate({ inputRange: [0, 1], outputRange: [0, 20] }) }] }]}
        />
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  track: { width: 51, height: 31, borderRadius: 16, padding: 2 },
  knob: {
    width: 27,
    height: 27,
    borderRadius: 13.5,
    backgroundColor: "#FFFFFF",
    shadowColor: "#000",
    shadowOpacity: 0.2,
    shadowRadius: 2.5,
    shadowOffset: { width: 0, height: 2 },
    elevation: 2,
  },
});
