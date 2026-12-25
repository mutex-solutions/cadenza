import type { ComponentRef, RefObject } from "react";
import { StyleSheet, View, type Text as NativeText } from "react-native";
import { newerLine, shortAgo, type RowItem } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { crumbs, metaLine } from "./artifactView";
import { MadeBy } from "./MadeBy";
import { OriginLine } from "./OriginLine";
import { PutBack } from "./PutBack";
import { RoundTabs } from "./RoundTabs";
import { StateLines } from "./StateLines";
import { LiveText } from "../../ui/spoken";

/** What an artifact is: where it comes from, its title, state and versions, and that a newer one is waiting. */
export function ArtifactHead(props: {
  view: ThreadView;
  sourceName?: string;
  row?: RowItem;
  tabs: { value: string; label: string }[];
  /** The version on screen. */
  shownId?: string;
  onVersion: (id: string) => void;
  newer?: string;
  onNewer: () => void;
  onRestore: () => void;
  /** Something about the artifact changed on the server, or may have. */
  onChanged: () => void;
  /** Where a screen reader starts when the artifact opens. */
  heading?: RefObject<ComponentRef<typeof NativeText> | null>;
}) {
  const { colors } = useTheme();
  const { view, row, tabs, shownId } = props;
  const t = view.thread;
  const where = crumbs(t, props.sourceName, row);
  return (
    <View style={styles.head}>
      <Text style={[styles.crumb, { color: colors.muted }]} accessibilityLabel={`Where this is: ${where.join(", ")}`}>
        {where.join(" · ")}
      </Text>
      <Text
        ref={props.heading}
        testID="artifact-title"
        accessibilityRole="header"
        accessibilityLabel={t.title || "Untitled"}
        textBreakStrategy="balanced"
        style={[styles.title, { color: colors.text }]}
      >
        {t.title?.replace(/([-_])(?=\S)/g, "$1\u200b") || "Untitled"}
      </Text>
      <Text testID="artifact-meta" style={[styles.meta, { color: colors.muted }]}>
        {metaLine(t, view.posts, shownId, shortAgo(t.updated_at), row)}
      </Text>
      <MadeBy posts={view.posts} id={shownId} thread={t} style={[styles.meta, { color: colors.muted }]} />
      {view.origin ? <OriginLine origin={view.origin} /> : null}
      <StateLines view={view} onRestore={props.onRestore} />
      {tabs.length > 1 ? <RoundTabs tabs={tabs} value={shownId ?? ""} onChange={props.onVersion} /> : null}
      {props.newer ? (
        <LiveText
          testID="newer-version"
          accessibilityRole="button"
          onPress={props.onNewer}
          style={[styles.newer, { color: colors.accentInk }]}
        >
          {newerLine(view.posts, props.newer)} · Show
        </LiveText>
      ) : null}
      <PutBack
        view={view}
        postId={shownId}
        onDone={(postId) => {
          props.onVersion(postId);
          props.onChanged();
        }}
        onRefused={props.onChanged}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  head: { paddingHorizontal: 16, paddingTop: 6 },
  crumb: { fontFamily: MONO, fontSize: 13, lineHeight: 24 },
  title: { fontFamily: MONO, fontSize: 30, lineHeight: 36, fontWeight: "700", letterSpacing: -0.6, marginTop: 8 },
  meta: { fontFamily: MONO, fontSize: 13, lineHeight: 23, marginTop: 4 },
  newer: { fontFamily: MONO, fontSize: 14, lineHeight: 24, paddingVertical: 10 },
});
