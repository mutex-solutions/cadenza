import { useEffect, useRef, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";

/**
 * How long "Up to date" stays after a check.
 * @internal Exported for its tests.
 */
export const UP_TO_DATE_MS = 1500;

/**
 * The line a pull on the library shows (plan §5.1, the mock's "Pull to
 * check"): Checking… while it checks, then Up to date for a moment.
 */
export function PullStatus(props: { refreshing: boolean }) {
  const { colors } = useTheme();
  const [done, setDone] = useState(false);
  const was = useRef(props.refreshing);

  useEffect(() => {
    const finished = was.current && !props.refreshing;
    was.current = props.refreshing;
    if (props.refreshing) setDone(false);
    if (!finished) return;
    setDone(true);
    const t = setTimeout(() => setDone(false), UP_TO_DATE_MS);
    return () => clearTimeout(t);
  }, [props.refreshing]);

  const text = props.refreshing ? "Checking…" : done ? "Up to date" : null;
  if (!text) return null;
  return (
    <Text accessibilityLiveRegion="polite" style={[styles.line, { color: colors.muted }]}>
      {text}
    </Text>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 13, textAlign: "center", paddingVertical: 6 },
});
