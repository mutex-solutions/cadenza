import { useEffect, useRef } from "react";
import { Animated, Easing, StyleSheet, View } from "react-native";
import { useTheme } from "../theme";

/** The look of an on/off switch: a track with a sliding knob. What holds it takes the tap and says what it is. */
export function SwitchTrack(props: { value: boolean; disabled?: boolean }) {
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
    <View
      style={[
        styles.track,
        // Off it is an outline: a filled track of the same grey reads as on.
        {
          backgroundColor: props.value ? colors.accent : "transparent",
          borderColor: props.value ? colors.accent : colors.edge,
          opacity: props.disabled ? 0.5 : 1,
        },
      ]}
    >
      <Animated.View
        style={[
          styles.knob,
          {
            backgroundColor: props.value ? colors.accentText : colors.edge,
            transform: [{ translateX: x.interpolate({ inputRange: [0, 1], outputRange: [0, 20] }) }],
          },
        ]}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  track: { width: 51, height: 31, borderRadius: 16, borderWidth: 2, padding: 3 },
  knob: { width: 21, height: 21, borderRadius: 10.5 },
});
