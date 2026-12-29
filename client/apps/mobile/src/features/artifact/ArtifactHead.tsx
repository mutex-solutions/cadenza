import { StyleSheet, View } from "react-native";
import { namedByItsText, newerLine, shortAgo, type Membership, type RowItem } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import { useTitleFocus } from "../../ui/useTitleFocus";
import { crumbs, metaLine } from "./artifactView";
import { MemberLine } from "./member/MemberLine";
import { MadeBy } from "./MadeBy";
import { OriginLine } from "./OriginLine";
import { PutBack } from "./PutBack";
import { RoundTabs } from "./RoundTabs";
import { StateLines } from "./StateLines";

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
  /** Set on somebody else's artifact. */
  member?: Membership;
  /** Nobody said yet whose it is. */
  pending?: boolean;
  onPeople: () => void;
  /** How many can open it, its owner too. */
  count?: number;
  /** How many were invited to your own and can't open it yet. */
  invited?: number;
  /** Something about the artifact changed on the server, or may have. */
  onChanged: () => void;
}) {
  const { colors } = useTheme();
  const { view, row, tabs, shownId, member, pending, count = 1, invited = 0 } = props;
  const received = !!member || !!pending;
  const t = view.thread;
  const heading = useTitleFocus(t.id);
  const where = pending ? [props.sourceName].filter(Boolean) : crumbs(t, props.sourceName, row, !!member);
  return (
    <View style={styles.head}>
      {where.length ? (
        <Text style={[styles.crumb, { color: colors.muted }]} accessibilityLabel={`Where this is: ${where.join(", ")}`}>
          {where.join(" · ")}
        </Text>
      ) : null}
      <Title
        ref={heading}
        testID="artifact-title"
        accessibilityRole="header"
        accessibilityLabel={t.title || "Untitled"}
        textBreakStrategy="balanced"
        // A name that is the text's first line stands there already.
        style={
          namedByItsText(
            view,
            view.posts.find((p) => p.id === shownId),
          )
            ? styles.spoken
            : [styles.title, { color: colors.text }]
        }
      >
        {t.title?.replace(/([-_])(?=\S)/g, "$1\u200b") || "Untitled"}
      </Title>
      <Text style={[styles.meta, { color: colors.muted }]}>
        <Text testID="artifact-meta">{metaLine(t, view.posts, shownId, shortAgo(t.updated_at), row)}</Text>
        {!pending && <MadeBy posts={view.posts} id={shownId} thread={t} />}
      </Text>
      {member ? (
        <MemberLine member={member} onPress={props.onPeople} />
      ) : !pending && (count > 1 || invited) ? (
        <MemberLine count={count} invited={invited} onPress={props.onPeople} />
      ) : null}
      {view.origin ? <OriginLine origin={view.origin} /> : null}
      <StateLines view={view} onRestore={received ? undefined : props.onRestore} />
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
        received={received && member?.role !== "edit"}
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
  title: { fontFamily: MONO, fontSize: 24, lineHeight: 30, fontWeight: "700", letterSpacing: -0.5, marginTop: 8 },
  // For a screen reader, which starts here.
  spoken: { fontFamily: MONO, position: "absolute", width: 1, height: 1, opacity: 0.01, overflow: "hidden" },
  meta: { fontFamily: MONO, fontSize: 13, lineHeight: 23, marginTop: 4 },
  newer: { fontFamily: MONO, fontSize: 14, lineHeight: 24, paddingVertical: 10 },
});
