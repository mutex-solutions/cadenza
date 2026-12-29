/** The line under the title of an artifact opened from a .cadenza file: who sent it, or for a copy saved from another source, what became of the original. */
import { useEffect, useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { copyLine, isSavedCopy, sourceForUrl, sourceId, watchOriginal, type Original } from "@cadenza/app-state";
import type { FileOrigin } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

export function OriginLine({ origin }: { origin: FileOrigin }) {
  const { colors } = useTheme();
  if (isSavedCopy(origin)) return <CopyLine origin={origin} source={origin.source} id={origin.artifact_id} />;
  return (
    <Text testID="artifact-origin" style={[styles.line, { color: colors.muted }]}>
      From a file · {origin.sender} · read-only
    </Text>
  );
}

function CopyLine({ origin, source, id }: { origin: FileOrigin; source: string; id: string }) {
  const { colors } = useTheme();
  const { sources, nav } = useShell();
  const from = sourceForUrl(sources.list ?? [], source);
  const conn = from && sources.conns[from.id];
  // Each source is asked with its own client, so only sources you are signed in to are asked, each with its own sign-in.
  const client = conn?.signedIn ? conn.client : undefined;
  const [original, setOriginal] = useState<Original>({ is: "unknown" });
  useEffect(() => watchOriginal(client, id, origin.version, setOriginal), [client, id, origin.version]);
  const name = from?.name ?? sourceId(source);
  const action =
    !from || !conn || original.is === "gone"
      ? null
      : conn.signedIn
        ? { title: "Open original", run: () => nav({ type: "open", source: from.id, id }) }
        : {
            title: `Sign in to ${name} to open the original`,
            run: () => nav({ type: "push", screen: { name: "add-source", url: from.url, trusted: true, toOpen: true } }),
          };
  return (
    <View>
      <Text testID="artifact-origin" style={[styles.line, { color: colors.muted }]}>
        {copyLine(origin, name, original)}
      </Text>
      {action ? (
        <Pressable testID="origin-open" accessibilityRole="button" onPress={action.run} style={styles.press}>
          <Text style={[styles.action, { color: colors.text }]}>{action.title}</Text>
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 13, lineHeight: 23, marginTop: 4 },
  press: { minHeight: 44, justifyContent: "center", alignSelf: "flex-start" },
  action: { fontFamily: MONO, fontSize: 13, lineHeight: 20, textDecorationLine: "underline" },
});
