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
  const again =
    state === "gone" ? attachWords.addAgain : (state === "failed" || state === "waits") && !file.refused ? attachWords.again : undefined;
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
        <Text style={[styles.name, { color: colors.text }]}>{name}</Text>
        <View style={styles.line}>
          <Text style={[styles.state, { color: bad ? colors.danger : colors.mutedOnFill }]}>{fileState(file)}</Text>
          {again ? (
            <View style={styles.link}>
              <LinkButton
                label={again}
                accessibilityLabel={state === "gone" ? attachWords.addAgainLabel(name) : attachWords.againLabel(name)}
                disabled={off}
                onPress={state === "gone" ? props.onAddAgain : () => attached.retry(id)}
              />
            </View>
          ) : null}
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
  words: { flex: 1, paddingVertical: 6, gap: 2 },
  name: { fontFamily: MONO, fontSize: 14, lineHeight: 19, fontWeight: "600" },
  // A link is as tall as a finger needs, and the box is not: the room it takes above and below is taken back.
  line: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", columnGap: 12 },
  link: { marginVertical: -13 },
  state: { fontFamily: MONO, fontSize: 12, lineHeight: 17 },
  // It lies in the box's own edge, so that nothing moves when the file is up.
  bar: { marginBottom: -6, height: 4, borderRadius: 2, overflow: "hidden", maxWidth: 160 },
  part: { height: 4 },
  x: { width: 44, height: 44, alignItems: "center", justifyContent: "center" },
});
