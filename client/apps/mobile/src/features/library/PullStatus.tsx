import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { MONO, useTheme } from "../../theme";
import { LiveText } from "../../ui/spoken";

/**
 * How long the end of a check stays.
 * @internal Exported for its tests.
 */
export const UP_TO_DATE_MS = 1500;

/** The line a pull on the library shows: Checking…, then for a moment how it ended: `result` as it was at that moment. */
export function PullStatus(props: { refreshing: boolean; result: string | null }) {
  const { colors } = useTheme();
  const [was, setWas] = useState(props.refreshing);
  const [end, setEnd] = useState<string | null>(null);
  if (was !== props.refreshing) {
    setWas(props.refreshing);
    setEnd(props.refreshing ? null : props.result);
  }

  useEffect(() => {
    if (end === null) return;
    const t = setTimeout(() => setEnd(null), UP_TO_DATE_MS);
    return () => clearTimeout(t);
  }, [end]);

  const text = props.refreshing ? "Checking…" : end;
  if (!text) return null;
  return <LiveText style={[styles.line, { color: colors.muted }]}>{text}</LiveText>;
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 13, textAlign: "center", paddingVertical: 6 },
});
