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
    <View style={[styles.track, { backgroundColor: props.value ? colors.accent : colors.muted, opacity: props.disabled ? 0.5 : 1 }]}>
      <Animated.View
        style={[
          styles.knob,
          { backgroundColor: colors.accentText, transform: [{ translateX: x.interpolate({ inputRange: [0, 1], outputRange: [0, 20] }) }] },
        ]}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  track: { width: 51, height: 31, borderRadius: 16, padding: 2 },
  knob: {
    width: 27,
    height: 27,
    borderRadius: 13.5,
    shadowColor: "#000",
    shadowOpacity: 0.2,
    shadowRadius: 2.5,
    shadowOffset: { width: 0, height: 2 },
    elevation: 2,
  },
});
