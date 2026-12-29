import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { MONO, useTheme } from "../../theme";
import { LiveText } from "../../ui/spoken";
import { UP_TO_DATE } from "./pullResult";

/**
 * How long the end of a check stays.
 * @internal Exported for its tests.
 */
export const UP_TO_DATE_MS = 1500;

/**
 * The line a pull on the library shows: Checking…, then for a moment how it ended: `result` as it was at that moment.
 * `failure` is what the library says went wrong in a line of its own, and which line that is: another line says the same
 * words again. One that came during the pull was said there, and this line stays quiet; one from before wasn't, and this
 * line says how the pull ended.
 */
export function PullStatus(props: { refreshing: boolean; result: string | null; failure?: string }) {
  const { colors } = useTheme();
  const failure = props.failure ?? "";
  const [was, setWas] = useState({ refreshing: props.refreshing, failure, came: false });
  const [end, setEnd] = useState<{ text: string | null; quiet: boolean } | null>(null);
  if (was.refreshing !== props.refreshing || was.failure !== failure) {
    const starts = props.refreshing && !was.refreshing;
    const came = !starts && (was.failure !== failure || was.came);
    setWas({ refreshing: props.refreshing, failure, came });
    if (starts) setEnd(null);
    else if (was.refreshing && !props.refreshing) {
      setEnd({ text: props.result, quiet: came && !!failure && props.result !== UP_TO_DATE });
    }
  }

  useEffect(() => {
    if (end === null) return;
    const t = setTimeout(() => setEnd(null), UP_TO_DATE_MS);
    return () => clearTimeout(t);
  }, [end]);

  const text = props.refreshing ? "Checking…" : end?.text;
  if (!text) return null;
  const quiet = !props.refreshing && !!end?.quiet;
  // A quiet end is a view of its own: new words in the live one that said Checking… would be said on Android.
  return (
    <LiveText key={quiet ? "quiet" : "said"} quiet={quiet} style={[styles.line, { color: colors.muted }]}>
      {text}
    </LiveText>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 13, textAlign: "center", paddingVertical: 6 },
});
