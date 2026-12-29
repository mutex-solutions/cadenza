import { useState } from "react";
import * as Clipboard from "expo-clipboard";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { exportTitle, hasReader, holdsOnlyQuestions, isOwnArtifact, publishedHint, setPublished, shareVersions } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Icon } from "../../ui/Icon";
import { IconButton } from "../../ui/IconButton";
import { Sheet } from "../../ui/Sheet";
import { signOf } from "../../ui/signOf";
import { SheetItem } from "../../ui/SheetItem";
import { MONO, useTheme } from "../../theme";
import { AccessSheet } from "./AccessSheet";
import { MemberMenu } from "./member/MemberMenu";
import { ShareSheet } from "./ShareSheet";
import { TraceSheet } from "./TraceSheet";
import { StarItem } from "./StarItem";
import { useArchive } from "./useArchive";
import { ExportSheet } from "../fileshare/ExportSheet";
import { SaveCopySheet } from "../fileshare/SaveCopySheet";

/** The artifact's bar: back through its pages, then to the library (or the sidebar icon on a Fold or tablet), and ⋯. */
export function ArtifactBar(props: {
  view: ThreadView | undefined;
  /** The version on screen: Export as a file saves this one. */
  version?: number;
  /** What the page on screen adds to the artifact's link, e.g. "?post=p_1&page=plan". */
  linkQuery?: string;
  onBack: () => void;
  /** Back goes to where you were in the pages before it leaves the artifact. */
  backInPages?: boolean;
  sidebar?: { shown: boolean; toggle: () => void; needsYou: number };
  onReply: () => void;
  /** Comment on a part: pick a block or spot in the body. */
  onComment?: () => void;
  onChanged: () => void;
  canTrace?: boolean;
  agentAccess?: string;
  /** The owner tapped the count in the heading. */
  closePeople?: () => void;
  /** Somebody else's artifact, or it isn't known yet whose: what only its owner does isn't offered. */
  received?: { edits: boolean; onPeople?: () => void; onLeave?: () => void };
}) {
  const { colors } = useTheme();
  const { client, sourceId } = useApp();
  const { sources, toast, nav } = useShell();
  const [trace, setTrace] = useState(false);
  const [menu, setMenu] = useState(false);
  const [access, setAccess] = useState<string | null>(null);
  // Kept from when Share opened: a version that arrives meanwhile changes neither what is shared nor what is said about it.
  const [share, setShare] = useState<{ id: string; version?: number; note?: string; linkQuery?: string } | null>(null);
  const [exporting, setExporting] = useState<string | null>(null);
  const [copying, setCopying] = useState(false);
  const t = props.view?.thread;
  const archive = useArchive(t?.id, props.onChanged);
  // A copy goes to another source: with only this one signed in there is nowhere to save it.
  const canCopy = (sources.list ?? []).some((s) => s.id !== sourceId && sources.conns[s.id]?.signedIn);
  const run = (f: () => void) => () => {
    setMenu(false);
    f();
  };
  const posts = props.view?.posts ?? [];
  function openShare() {
    if (!t) return;
    const { version, note } = shareVersions(
      posts,
      posts.find((p) => p.seq === props.version),
    );
    setShare({ id: t.id, version, note, linkQuery: props.linkQuery });
  }
  async function publish(on: boolean) {
    if (!t) return;
    try {
      const said = await setPublished(client, t.id, on);
      toast(said.text, () => void said.undo().then(props.onChanged, (e: unknown) => toast(errorText(e))), said.ms);
    } catch (err) {
      toast(errorText(err));
    }
    props.onChanged(); // agents are out also when a page could not be closed
  }
  const shown = props.view?.posts.find((p) => p.seq === props.version);
  const heard = !props.view || hasReader(props.view, shown);
  // The viewer lets you pick a part of an attachment, not of a version that is only text, such as a canvas.
  const hasParts = !!shown?.attachments.length;
  const { received } = props;
  const editCanvas = () => t && nav({ type: "push", screen: { name: "canvas", source: sourceId, id: t.id } });
  const writes = heard && !!received?.edits;
  return (
    <View style={styles.bar}>
      {props.sidebar ? (
        <IconButton
          icon="panel"
          label={props.sidebar.shown ? "Hide sidebar" : "Show sidebar"}
          badge={props.sidebar.needsYou}
          onPress={props.sidebar.toggle}
        />
      ) : (
        <Pressable
          testID="back"
          accessibilityRole="button"
          accessibilityLabel={props.backInPages ? "Back to where you were in this artifact" : "Back to the library"}
          onPress={props.onBack}
          style={({ pressed }) => [styles.back, { transform: [{ scale: pressed ? 0.96 : 1 }] }]}
        >
          <Icon name="back" size={26} color={colors.text} />
          <Text style={[styles.backText, { color: colors.text }]}>{props.backInPages ? "Back" : "Library"}</Text>
        </Pressable>
      )}
      <View style={styles.fill} />
      <IconButton icon="dots" label="More" onPress={() => setMenu(true)} testID="artifact-more" />
      <Sheet visible={menu && !!t} title={t?.title || "Untitled"} onClose={() => setMenu(false)}>
        {t && received ? (
          <MemberMenu
            id={t.id}
            onEdit={received.edits && t.kind === "canvas" ? editCanvas : undefined}
            onReply={writes ? props.onReply : undefined}
            onComment={writes && hasParts ? props.onComment : undefined}
            onRead={!writes && props.view?.replies.length ? props.onReply : undefined}
            onPeople={received.onPeople}
            onLeave={received.onLeave}
            onClose={() => setMenu(false)}
          />
        ) : (
          <CellGroup>
            {t?.kind === "canvas" ? (
              <SheetItem icon="canvas" label="Edit note" testID="menu-edit-canvas" onPress={run(editCanvas)} />
            ) : null}
            {heard ? <SheetItem icon="pen" label={S.menu.reply} onPress={run(props.onReply)} /> : null}
            {heard && hasParts && props.onComment ? (
              <SheetItem
                icon="pen"
                label="Comment on a part"
                hint="Tap a block or a spot"
                testID="menu-comment"
                onPress={run(props.onComment)}
              />
            ) : null}
            {holdsOnlyQuestions(posts) ? (
              <Cell title={S.menu.nothingToShare} />
            ) : (
              <SheetItem icon="share" label="Share" testID="menu-share" onPress={run(openShare)} />
            )}
            <SheetItem
              icon={signOf(props.agentAccess)}
              label={S.menu.whoCanRead}
              hint={props.agentAccess}
              onPress={run(() => t && setAccess(t.id))}
            />
            {props.canTrace ? <SheetItem icon="clock" label={S.artifact.trace} onPress={run(() => setTrace(true))} /> : null}
            {t ? <StarItem id={t.id} onPick={() => setMenu(false)} /> : null}
            <SheetItem
              icon="copy"
              label="Copy id for agents"
              said="Copy id for agents"
              hint={t ? `cadenza open ${t.id}` : undefined}
              onPress={run(() => t && void Clipboard.setStringAsync(`cadenza open ${t.id}`).then(() => toast("Copied")))}
            />
            {canCopy ? (
              <SheetItem
                icon="copy"
                label="Save a copy"
                hint="A frozen copy you own, on another source"
                testID="menu-save-copy"
                onPress={run(() => setCopying(true))}
              />
            ) : null}
            <SheetItem icon="dl" label="Export as a file" testID="menu-export" onPress={run(() => t && setExporting(t.id))} />
            {t && isOwnArtifact(t) ? (
              <SheetItem
                icon="lock"
                label={t.unpublished ? "Publish again" : "Unpublish"}
                hint={publishedHint(t.unpublished)}
                testID="menu-unpublish"
                onPress={run(() => void publish(!!t.unpublished))}
              />
            ) : null}
            <SheetItem
              icon="dl"
              label={t?.status === "archived" ? S.menu.restore : S.menu.archive}
              onPress={run(() => archive(t?.status !== "archived"))}
            />
          </CellGroup>
        )}
      </Sheet>
      {trace && t && props.canTrace ? <TraceSheet key={t.id} id={t.id} posts={posts} onClose={() => setTrace(false)} /> : null}
      <AccessSheet id={access} artifact={t && { kind: t.kind, origin: props.view?.origin }} onClose={() => setAccess(null)} />
      <SaveCopySheet from={copying && t ? { source: sourceId, id: t.id, title: t.title } : null} onClose={() => setCopying(false)} />
      <ExportSheet
        id={exporting}
        title={exportTitle(t?.title || "Untitled", posts, props.version)}
        version={props.version}
        onClose={() => setExporting(null)}
      />
      <ShareSheet
        {...share}
        startAtPeople={!!props.closePeople}
        id={share?.id ?? (props.closePeople ? t?.id : undefined) ?? null}
        title={t?.title || "Untitled"}
        kind={t?.kind}
        latest={shareVersions(posts).latest}
        onAgents={() => {
          props.closePeople?.();
          setShare(null);
          if (t) setAccess(t.id);
        }}
        onClose={() => {
          props.closePeople?.();
          setShare(null);
        }}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { flexDirection: "row", alignItems: "center", minHeight: 48, paddingHorizontal: 8, gap: 4 },
  back: { flexDirection: "row", alignItems: "center", gap: 2, minHeight: 44, paddingLeft: 2, paddingRight: 10, borderRadius: 22 },
  backText: { fontFamily: MONO, fontSize: 16 },
  fill: { flex: 1 },
});
