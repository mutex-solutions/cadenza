import { type Ref, useContext, useImperativeHandle, useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { attachArtifactWords, artifactsText, keptArtifacts, MAX_ARTIFACTS, type Words } from "@cadenza/app-state";
import { MONO, useTheme } from "../../../theme";
import { Icon } from "../../../ui/Icon";
import { Text } from "../../../ui/Text";
import { WritersContext } from "../writers";
import { ArtifactPicker } from "./ArtifactPicker";
import { ArtifactReminder } from "./ArtifactReminder";
import { AttachButton } from "./AttachButton";

/**
 * The notes and uploads that go with an answer or a comment, and the way to add one. Before anything is sent it says who
 * can read them from then on. Nothing where the server can't take them.
 */
export function ArtifactsRow(props: {
  openPicker?: Ref<() => void>;
  words: Pick<Words, "artifacts">;
  off: boolean;
  reminderInFooter?: boolean;
  onChange: (artifacts: string | undefined) => void;
}) {
  const { colors } = useTheme();
  const { attachTo, owner } = useContext(WritersContext);
  const [picking, setPicking] = useState(false);
  useImperativeHandle(props.openPicker, () => () => setPicking(true), []);
  const list = keptArtifacts(props.words);
  if (!attachTo) return null;
  const full = list.length >= MAX_ARTIFACTS;
  return (
    <>
      <AttachButton
        testID="attach-artifact"
        icon="canvas"
        label={attachArtifactWords.action}
        off={props.off || full}
        onPress={() => setPicking(true)}
      />
      {list.length ? (
        <View style={styles.box}>
          {list.map((a) => (
            <View key={a.id} testID="attached-artifact" style={[styles.item, { backgroundColor: colors.sheet2 }]}>
              <Text style={[styles.name, { color: colors.text }]}>{a.title || "Untitled"}</Text>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={attachArtifactWords.remove(a.title)}
                accessibilityState={{ disabled: props.off }}
                disabled={props.off}
                onPress={() => props.onChange(artifactsText(list.filter((x) => x.id !== a.id)))}
                style={styles.x}
              >
                <Icon name="close" size={18} color={props.off ? colors.muted : colors.text} />
              </Pressable>
            </View>
          ))}
          {full ? <Text style={[styles.hint, { color: colors.mutedOnFill }]}>{attachArtifactWords.tooMany}</Text> : null}
          {props.words.artifacts && !props.reminderInFooter ? <ArtifactReminder artifacts={props.words.artifacts} /> : null}
        </View>
      ) : null}
      {picking && !full && !props.off ? (
        <ArtifactPicker
          to={attachTo}
          owner={owner}
          taken={list.map((a) => a.id)}
          onClose={() => setPicking(false)}
          onPick={(a) => {
            props.onChange(artifactsText([...list, a]));
            setPicking(false);
          }}
        />
      ) : null}
    </>
  );
}

const styles = StyleSheet.create({
  box: { gap: 8, width: "100%" },
  item: { flexDirection: "row", alignItems: "center", borderRadius: 10, paddingLeft: 12, minHeight: 48 },
  name: { flex: 1, fontFamily: MONO, fontSize: 14, lineHeight: 19, fontWeight: "600", paddingVertical: 6 },
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  x: { width: 44, height: 44, alignItems: "center", justifyContent: "center" },
});
