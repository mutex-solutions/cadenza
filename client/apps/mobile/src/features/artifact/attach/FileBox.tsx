import { useState } from "react";
import { Image, Pressable, StyleSheet, View } from "react-native";
import { attachWords, fileKind, fileState, type AttachedFile } from "@cadenza/app-state";
import { MONO, useTheme } from "../../../theme";
import { Icon } from "../../../ui/Icon";
import { LinkButton } from "../../../ui/LinkButton";
import { Text } from "../../../ui/Text";
import type { Attached } from "./useAttached";

/** One attached file: a small picture or its kind, its name, how far it is, and what to do with it. */
export function FileBox(props: { file: AttachedFile; attached: Attached; off: boolean; onAddAgain: () => void }) {
  const { colors } = useTheme();
  const { file, attached, off } = props;
  const { id, name, state } = file;
  // The address that failed, not only that one did: a picked file moves to the app's folder while it is being shown.
  const [unseen, setUnseen] = useState<string>();
  const bad = state === "failed" || state === "gone";
  const uri = file.type.startsWith("image/") ? attached.uriOf(id) : undefined;
  return (
    <View testID="attached-file" style={[styles.box, { backgroundColor: colors.sheet2, borderColor: bad ? colors.danger : colors.sheet2 }]}>
      <View
        style={[styles.pic, { backgroundColor: colors.surface }]}
        accessibilityElementsHidden
        importantForAccessibility="no-hide-descendants"
      >
        {uri && uri !== unseen ? (
          <Image testID="attached-picture" source={{ uri }} style={styles.image} onError={() => setUnseen(uri)} />
        ) : (
          <Text style={[styles.kind, { color: colors.text2 }]}>{fileKind(file).slice(0, 4)}</Text>
        )}
      </View>
      <View style={styles.words}>
        <View accessible accessibilityLabel={`${name}, ${fileState(file)}`}>
          <Text numberOfLines={2} style={[styles.name, { color: colors.text }]}>
            {name}
          </Text>
          <Text style={[styles.state, { color: bad ? colors.danger : colors.mutedOnFill }]}>{fileState(file)}</Text>
        </View>
        {state === "up" ? (
          <View
            accessible
            accessibilityRole="progressbar"
            accessibilityLabel={attachWords.goingUp(name)}
            accessibilityValue={{ min: 0, max: 100, now: Math.round(file.part * 100) }}
            style={[styles.bar, { backgroundColor: colors.lineStrong }]}
          >
            <View style={[styles.part, { backgroundColor: colors.accent, width: `${Math.round(file.part * 100)}%` }]} />
          </View>
        ) : null}
        {(state === "failed" || state === "waits") && !file.refused ? (
          <LinkButton
            label={attachWords.again}
            accessibilityLabel={attachWords.againLabel(name)}
            disabled={off}
            onPress={() => attached.retry(id)}
          />
        ) : null}
        {state === "gone" ? (
          <LinkButton
            label={attachWords.addAgain}
            accessibilityLabel={attachWords.addAgainLabel(name)}
            disabled={off}
            onPress={props.onAddAgain}
          />
        ) : null}
      </View>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={attachWords.remove(name)}
        accessibilityState={{ disabled: off }}
        disabled={off}
        onPress={() => attached.remove(id)}
        style={styles.x}
      >
        <Icon name="close" size={18} color={off ? colors.muted : colors.text} />
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  box: { flexDirection: "row", alignItems: "center", gap: 10, borderWidth: 1, borderRadius: 10, paddingLeft: 8, minHeight: 52 },
  pic: { width: 36, height: 36, borderRadius: 6, overflow: "hidden", alignItems: "center", justifyContent: "center" },
  image: { width: 36, height: 36 },
  kind: { fontFamily: MONO, fontSize: 10, fontWeight: "700" },
  words: { flex: 1, paddingVertical: 6, gap: 4 },
  name: { fontFamily: MONO, fontSize: 14, lineHeight: 19, fontWeight: "600" },
  state: { fontFamily: MONO, fontSize: 12, lineHeight: 17 },
  bar: { height: 4, borderRadius: 2, overflow: "hidden", maxWidth: 160 },
  part: { height: 4 },
  x: { width: 44, height: 44, alignItems: "center", justifyContent: "center" },
});
