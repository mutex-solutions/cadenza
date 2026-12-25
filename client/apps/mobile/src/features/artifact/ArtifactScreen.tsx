import { artifactCards, followSessions } from "@cadenza/app-state";
import { useEffect, useMemo, useRef, useState } from "react";
import { Pressable, RefreshControl, ScrollView, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { agentLabel, shortAgo, statusLabel, type RowItem } from "@cadenza/app-state";
import { useLibrary } from "../../app/shell";
import type { ThreadView } from "@cadenza/app-transport/api";
import { PostWebView } from "./PostWebView";
import { ReplyPanel } from "./reply/ReplyPanel";
import { ApiError } from "@cadenza/app-transport";
import { errorText, useApp, useSync } from "../../context";
import type { HostPost } from "../../lib/bridge";
import { notSaved } from "../../lib/kept/files";
import { MONO, useTheme } from "../../theme";
import { AccessCard } from "./AccessCard";
import { PublishCards } from "./PublishCards";
import { ArtifactBar } from "./ArtifactBar";
import { CommentSheet, type CommentTarget } from "./CommentSheet";
import { AnsweredCard } from "./AnsweredCard";
import { AskCard } from "./AskCard";
import { crumbs, markersOf, metaLine, roundTabs } from "./artifactView";
import { OriginLine } from "./OriginLine";
import { PutBack } from "./PutBack";
import { RoundTabs } from "./RoundTabs";
import { useArtifactRequests } from "./useArtifactRequests";
import { useFullScreen } from "./useFullScreen";
import { useKeptFiles } from "./useKeptFiles";
import { useMarkRead } from "./useMarkRead";
import { useRememberOpened } from "./useRememberOpened";
import { UnsentCard } from "./UnsentCard";
import { useShownPost, useUnsent } from "./useWords";

/**
 * One artifact: its header, round tabs, the agent's request cards, then the chosen round in the locked-down viewer.
 * One scroll view holds all of it, so nothing is pinned over the body. A web page in full screen hides the rest.
 */
export function ArtifactScreen(props: {
  id: string;
  sourceName?: string;
  /** A web page fills the screen, or no longer does. It must keep its identity. */
  onFullScreen?: (on: boolean) => void;
  bar: { onBack: () => void; sidebar?: { shown: boolean; toggle: () => void; needsYou: number } };
}) {
  const { colors } = useTheme();
  const { sync, serverUrl } = useApp();
  const syncState = useSync();
  const view: ThreadView | undefined = syncState.threads[props.id];
  const unavailable = syncState.unavailable[props.id];
  const [failure, setFailure] = useState<unknown>();
  const [panel, setPanel] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [picking, setPicking] = useState<string | null>(null);
  const [comment, setComment] = useState<CommentTarget | null>(null);
  const full = useFullScreen(props.onFullScreen);
  // Hidden, not removed: a half-written answer stays, and the WebView does not reload.
  const around = full.on && styles.hidden;
  const req = useArtifactRequests(props.id, view);
  // The library row carries what the thread doesn't: the template, the repo and the session.
  const lib = useLibrary();
  const listed = useMemo(
    () => lib.libs.flatMap((l) => l.items).find((x) => x.id === props.id) as RowItem | undefined,
    [lib.libs, props.id],
  );
  // Answering can take the row out of a filtered library: what it said still holds.
  const lastRow = useRef(listed);
  if (listed) lastRow.current = listed;
  const row = listed ?? lastRow.current;
  useMarkRead(props.id, view);
  useRememberOpened(props.id, view?.thread.title, row);

  const offline = syncState.connection === "offline";
  const has = view !== undefined;
  // With a saved artifact on screen, the saved line says the source is out of reach: no error to outlast it. One that
  // was gone and is back has none either.
  const quiet = failure === undefined || (has && failure instanceof ApiError && (failure.offline || failure.kind === "not_found"));
  const error = quiet ? "" : errorText(failure);

  useEffect(() => {
    sync.openThread(props.id).catch(setFailure);
  }, [sync, props.id]);
  useEffect(() => followSessions(sync, props.id), [sync, props.id]);
  // One that wasn't saved loads by itself once the source is back.
  const unreached = !has && failure instanceof ApiError && failure.offline;
  useEffect(() => {
    if (unreached && !offline) sync.openThread(props.id).then(() => setFailure(undefined), setFailure);
  }, [sync, props.id, unreached, offline]);

  const all = view?.posts ?? [];
  const latest = all[all.length - 1];
  // A new round arriving moves the tabs to it unless another round was picked, or something is being written here.
  const { shown, pick: setRound } = useShownPost(view, panel || !!picking || !!comment);
  const unsent = useUnsent(view, shown?.id);
  const posts: HostPost[] = useMemo(
    () => (shown ? [{ id: shown.id, title: shown.title, summary_html: shown.summary_html, attachments: shown.attachments }] : []),
    [shown],
  );
  const markers = useMemo(() => markersOf(view?.replies ?? []), [view?.replies]);
  const refresh = () => sync.refreshThread(props.id).then(() => setFailure(undefined), setFailure);
  const kept = useKeptFiles(shown?.attachments);
  const missing = notSaved(kept.notKept);

  const t = view?.thread;
  // Cards belong to the version shown; others get a one-line pointer.
  const cards = view ? artifactCards(view, shown?.id) : null;
  const open = cards ? [...cards.reviews, ...cards.questions] : [];
  const elsewhere = cards?.elsewhere ?? [];
  const tabs = roundTabs(all, view?.questions, t?.title);
  return (
    <View style={[styles.root, { backgroundColor: colors.bg }]}>
      <View testID="artifact-bar" style={around}>
        <ArtifactBar
          {...props.bar}
          view={view}
          version={shown?.seq}
          onReply={() => setPanel(true)}
          onComment={shown ? () => setPicking(shown.id) : undefined}
          onChanged={() => void refresh()}
        />
      </View>
      {picking ? (
        <Pressable
          testID="picking"
          accessibilityRole="button"
          accessibilityLabel="Tap the part to comment on. Tap here to stop."
          onPress={() => setPicking(null)}
          style={[styles.picking, { backgroundColor: colors.accentSoft }]}
        >
          <Text style={[styles.note, { color: colors.accentInk }]}>Tap the part you want to comment on · Cancel</Text>
        </Pressable>
      ) : null}
      {!t && unreached ? (
        <View testID="artifact-unreached" style={styles.head}>
          {row?.title ? (
            <Text accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
              {row.title}
            </Text>
          ) : null}
          <Text style={[styles.meta, { color: colors.muted }]}>
            Can&apos;t reach {props.sourceName ?? "the source"}, and this isn&apos;t saved on this phone. It opens here once the source is
            back.
          </Text>
        </View>
      ) : !t ? (
        <Text style={[styles.note, { color: error || unavailable ? colors.danger : colors.muted }]}>
          {error || (unavailable ? errorText(unavailable) : "Loading…")}
        </Text>
      ) : (
        <>
          {/* "handled": with the keyboard up, the first tap on Send sends instead of only closing the keyboard. */}
          <ScrollView
            ref={full.scroll}
            testID="artifact-scroll"
            style={styles.fill}
            contentContainerStyle={full.on ? styles.whole : styles.content}
            scrollEnabled={!full.on}
            onScroll={(e) => full.onScroll(e.nativeEvent.contentOffset.y)}
            scrollEventThrottle={64}
            onContentSizeChange={full.onContentSizeChange}
            keyboardShouldPersistTaps="handled"
            keyboardDismissMode="interactive"
            refreshControl={
              <RefreshControl
                enabled={!full.on}
                refreshing={refreshing}
                tintColor={colors.muted}
                onRefresh={() => {
                  setRefreshing(true);
                  void refresh().finally(() => setRefreshing(false));
                }}
              />
            }
          >
            <View testID="artifact-around" style={around}>
              <View style={styles.head}>
                <Text
                  style={[styles.crumb, { color: colors.muted }]}
                  accessibilityLabel={`Where this is: ${crumbs(t, props.sourceName, row).join(", ")}`}
                >
                  {crumbs(t, props.sourceName, row).join(" · ")}
                </Text>
                <Text
                  testID="artifact-title"
                  accessibilityRole="header"
                  accessibilityLabel={t.title || "Untitled"}
                  textBreakStrategy="balanced"
                  style={[styles.title, { color: colors.text }]}
                >
                  {t.title?.replace(/([-_])(?=\S)/g, "$1\u200b") || "Untitled"}
                </Text>
                <Text testID="artifact-meta" style={[styles.meta, { color: colors.muted }]}>
                  {metaLine(t, all, shown?.id, shortAgo(t.updated_at), row)}
                </Text>
                {view.origin ? <OriginLine origin={view.origin} /> : null}
                {t.status === "approved" || t.status === "changes_requested" ? (
                  <Text style={[styles.state, { color: t.status === "approved" ? colors.good : colors.text2 }]}>
                    {statusLabel(t.status)}
                  </Text>
                ) : null}
                {t.unpublished ? (
                  <Text testID="artifact-unpublished" style={[styles.state, { color: colors.text2 }]}>
                    Unpublished. Agents you allowed see nothing until you publish again.
                  </Text>
                ) : null}
                {t.summary ? (
                  <Text testID="artifact-summary" style={[styles.meta, { color: colors.text2 }]}>
                    Finished: {t.summary}
                  </Text>
                ) : null}
                {tabs.length > 1 ? <RoundTabs tabs={tabs} value={shown?.id ?? ""} onChange={setRound} /> : null}
                <PutBack
                  view={view}
                  postId={shown?.id}
                  onDone={(postId) => {
                    setRound(postId);
                    void refresh();
                  }}
                  onRefused={() => void refresh()}
                />
              </View>
              {offline ? (
                <Text testID="artifact-saved" style={[styles.note, { color: colors.muted }]}>
                  Can&apos;t reach {props.sourceName ?? "the source"}. Showing what was saved.
                  {missing ? ` ${missing}` : ""}
                </Text>
              ) : error || req.error ? (
                <Text style={[styles.note, { color: colors.danger }]}>{error || req.error}</Text>
              ) : missing ? (
                <Text testID="artifact-not-saved" style={[styles.note, { color: colors.muted }]}>
                  {missing}
                </Text>
              ) : null}
              {open.map((q) => (
                <AskCard key={q.id} q={q} agent={t.agent} latestPostId={latest?.id} posts={all} onDone={() => void refresh()} />
              ))}
              {unsent.map((u) => (
                <UnsentCard key={u.key} unsent={u} />
              ))}
              {cards?.answered.map((c) => (
                <AnsweredCard key={c.reply.id} card={c} agent={t.agent} posts={all} onDone={() => void refresh()} />
              ))}
              {elsewhere.map((q) => {
                const p = all.find((x) => x.id === q.post_id);
                return (
                  <Text
                    key={q.id}
                    accessibilityRole="button"
                    onPress={p ? () => setRound(p.id) : undefined}
                    style={[styles.note, { color: colors.text2 }]}
                  >
                    {q.review ? "A review" : "A question"} waits on{" "}
                    {p ? (tabs.find((x) => x.value === p.id)?.label ?? "another version") : "another version"}
                    {p ? " · Show it" : ""}
                  </Text>
                );
              })}
              {req.requests.map((r) => (
                <AccessCard key={r.id} req={r} session={req.sessionOf(r.session_id)} onDone={() => void req.reload()} />
              ))}
              <PublishCards req={req} above={open.length + (cards?.answered.length ?? 0) + req.requests.length} />
            </View>
            <PostWebView
              serverUrl={serverUrl}
              posts={posts}
              markers={markers}
              resolveFile={kept.resolveFile}
              viewer={kept.viewer}
              part={kept.part}
              openKept={(sha256) => void kept.openKept(sha256)}
              readKept={kept.readKept}
              pickFor={picking}
              full={full.on}
              onFull={full.set}
              onSpot={(postId, spot) => {
                setPicking(null);
                if (spot) setComment({ postId, spot });
              }}
            />
          </ScrollView>
          {view ? (
            <ReplyPanel view={view} postId={shown?.id} visible={panel} onClose={() => setPanel(false)} onSent={() => void refresh()} />
          ) : null}
          <CommentSheet
            target={comment}
            agent={t ? agentLabel(t.agent) : "the agent"}
            onClose={() => setComment(null)}
            onSent={() => void refresh()}
          />
        </>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  fill: { flex: 1 },
  hidden: { display: "none" },
  whole: { flexGrow: 1 },
  content: { paddingBottom: 40 },
  head: { paddingHorizontal: 16, paddingTop: 6 },
  note: { fontFamily: MONO, fontSize: 14, padding: 16 },
  picking: { marginHorizontal: 16, borderRadius: 12 },
  crumb: { fontFamily: MONO, fontSize: 13, lineHeight: 24 },
  title: { fontFamily: MONO, fontSize: 30, lineHeight: 36, fontWeight: "700", letterSpacing: -0.6, marginTop: 8 },
  meta: { fontFamily: MONO, fontSize: 13, lineHeight: 23, marginTop: 4 },
  state: { fontFamily: MONO, fontSize: 13, fontWeight: "600", marginTop: 10 },
});
