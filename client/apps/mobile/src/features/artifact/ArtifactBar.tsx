import { useState } from "react";
import * as Clipboard from "expo-clipboard";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { S } from "@cadenza/strings";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { IconButton } from "../../ui/IconButton";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { MONO, useTheme } from "../../theme";
import { AccessSheet } from "./AccessSheet";

/**
 * The artifact's bar: back to the library (or the sidebar icon on a Fold or
 * tablet, with the needs-you count) and ⋯, the menu about this artifact.
 */
export function ArtifactBar(props: {
  view: ThreadView | undefined;
  onBack: () => void;
  sidebar?: { shown: boolean; toggle: () => void; needsYou: number };
  onReply: () => void;
  onChanged: () => void;
}) {
  const { colors } = useTheme();
  const { client, sourceId } = useApp();
  const { sources, toast } = useShell();
  const [menu, setMenu] = useState(false);
  const [access, setAccess] = useState<string | null>(null);
  const t = props.view?.thread;
  const run = (f: () => void) => () => {
    setMenu(false);
    f();
  };
  async function setStatus(status: string) {
    if (!t) return;
    try {
      await client.call("thread-status", { params: { id: t.id }, body: { status } });
      props.onChanged();
      toast(status === "archived" ? "Archived" : "Reopened", () => void setStatus(status === "archived" ? "active" : "archived"));
    } catch (err) {
      toast(errorText(err));
    }
  }
  return (
    <View style={[styles.bar, { borderBottomColor: colors.line }]}>
      {props.sidebar ? (
        <IconButton
          glyph="▤"
          label={props.sidebar.shown ? "Hide the sidebar" : "Show the library"}
          badge={props.sidebar.needsYou}
          onPress={props.sidebar.toggle}
        />
      ) : (
        <Pressable
          testID="back"
          accessibilityRole="button"
          accessibilityLabel="Back to the library"
          onPress={props.onBack}
          style={styles.back}
        >
          <Text style={[styles.backText, { color: colors.text }]}>‹ Library</Text>
        </Pressable>
      )}
      <View style={styles.fill} />
      <IconButton glyph="⋯" label="More" onPress={() => setMenu(true)} testID="artifact-more" />
      <Sheet visible={menu && !!t} title={t?.title || "Untitled"} onClose={() => setMenu(false)}>
        <SheetItem label={S.menu.reply} onPress={run(props.onReply)} />
        <SheetItem label="Who can read this" onPress={run(() => t && setAccess(t.id))} />
        <SheetItem
          label="Star"
          hint="Keep it at the top"
          onPress={run(() => t && void sources.library.star(sourceId, t.id, true).then(() => toast("Starred")))}
        />
        <SheetItem
          label="Copy id for agents"
          hint={t ? `cadenza open ${t.id}` : undefined}
          onPress={run(() => t && void Clipboard.setStringAsync(`cadenza open ${t.id}`).then(() => toast("Copied")))}
        />
        <SheetItem
          label={t?.status === "archived" ? "Reopen" : "Archive"}
          onPress={run(() => void setStatus(t?.status === "archived" ? "active" : "archived"))}
        />
      </Sheet>
      <AccessSheet id={access} onClose={() => setAccess(null)} />
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { flexDirection: "row", alignItems: "center", minHeight: 52, paddingHorizontal: 4, borderBottomWidth: StyleSheet.hairlineWidth },
  back: { minHeight: 48, justifyContent: "center", paddingHorizontal: 10 },
  backText: { fontFamily: MONO, fontSize: 15 },
  fill: { flex: 1 },
});
