import { useEffect, useMemo, useState } from "react";
import { ScrollView, StyleSheet, Text, View } from "react-native";
import { statusLabel, timeAgo } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { PostWebView } from "./PostWebView";
import { ReplyPanel } from "./reply/ReplyPanel";
import { errorText, useApp, useSync } from "../../context";
import type { HostPost } from "../../lib/bridge";
import { MONO, useTheme } from "../../theme";
import { AccessCard } from "./AccessCard";
import { ArtifactBar } from "./ArtifactBar";
import { AskCard } from "./AskCard";
import { crumbs, markersOf } from "./artifactView";
import { useArtifactRequests } from "./useArtifactRequests";
import { useMarkRead } from "./useMarkRead";

/**
 * One artifact (plan §5.3, §5.4): where it is, its title, the cards for
 * what an agent asks (only when it asks, R32), then the artifact itself in
 * the locked-down viewer. Reply lives in ⋯, never a default button.
 */
export function ArtifactScreen(props: {
  id: string;
  sourceName?: string;
  bar: { onBack: () => void; sidebar?: { shown: boolean; toggle: () => void; needsYou: number } };
}) {
  const { colors } = useTheme();
  const { sync, serverUrl, files } = useApp();
  const syncState = useSync();
  const view: ThreadView | undefined = syncState.threads[props.id];
  const unavailable = syncState.unavailable[props.id];
  const [error, setError] = useState("");
  const [panel, setPanel] = useState(false);
  const req = useArtifactRequests(props.id, view);
  useMarkRead(props.id, view);

  useEffect(() => {
    sync.openThread(props.id).catch((err: unknown) => setError(errorText(err)));
  }, [sync, props.id]);

  const posts: HostPost[] = useMemo(
    () => (view?.posts ?? []).map((p) => ({ id: p.id, title: p.title, summary_html: p.summary_html, attachments: p.attachments })),
    [view?.posts],
  );
  const markers = useMemo(() => markersOf(view?.replies ?? []), [view?.replies]);
  const refresh = () => void sync.refreshThread(props.id).catch((err: unknown) => setError(errorText(err)));

  const t = view?.thread;
  const open = (view?.questions ?? []).filter((q) => q.status === "open");
  const latestPostId = view?.posts[view.posts.length - 1]?.id;
  return (
    <View style={[styles.root, { backgroundColor: colors.bg }]}>
      <ArtifactBar {...props.bar} view={view} onReply={() => setPanel(true)} onChanged={refresh} />
      {!t ? (
        <Text style={[styles.note, { color: error || unavailable ? colors.danger : colors.muted }]}>
          {error || (unavailable ? errorText(unavailable) : "Loading…")}
        </Text>
      ) : (
        <>
          {/* "handled": with the keyboard up, the first tap on Send sends instead of only closing the keyboard. */}
          <ScrollView testID="artifact-top" style={styles.top} contentContainerStyle={styles.topIn} keyboardShouldPersistTaps="handled">
            <Text
              style={[styles.crumb, { color: colors.muted }]}
              accessibilityLabel={`Where this is: ${crumbs(t, props.sourceName).join(", ")}`}
            >
              {crumbs(t, props.sourceName).join(" · ")}
            </Text>
            <Text testID="artifact-title" accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
              {t.title || "Untitled"}
            </Text>
            <Text style={[styles.meta, { color: colors.muted }]}>
              {statusLabel(t.status)} · {timeAgo(t.updated_at)}
            </Text>
            {t.summary ? (
              <Text testID="artifact-summary" style={[styles.meta, { color: colors.muted }]}>
                Finished: {t.summary}
              </Text>
            ) : null}
            {error || req.error ? <Text style={[styles.meta, { color: colors.danger }]}>{error || req.error}</Text> : null}
            {open.map((q) => (
              <AskCard key={q.id} q={q} agent={t.agent} latestPostId={latestPostId} onDone={refresh} />
            ))}
            {req.requests.map((r) => (
              <AccessCard key={r.id} req={r} session={req.sessionOf(r.session_id)} onDone={() => void req.reload()} />
            ))}
          </ScrollView>
          <PostWebView serverUrl={serverUrl} posts={posts} markers={markers} resolveFile={(sha) => files.get(sha)} />
          {view ? <ReplyPanel view={view} visible={panel} onClose={() => setPanel(false)} onSent={refresh} /> : null}
        </>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  top: { flexGrow: 0, maxHeight: "60%" },
  topIn: { paddingBottom: 6 },
  note: { fontFamily: MONO, fontSize: 14, padding: 16 },
  crumb: { fontFamily: MONO, fontSize: 12, paddingHorizontal: 16, paddingTop: 4 },
  title: { fontFamily: MONO, fontSize: 24, fontWeight: "700", letterSpacing: -0.6, paddingHorizontal: 16, paddingTop: 6 },
  meta: { fontFamily: MONO, fontSize: 13, paddingHorizontal: 16, paddingVertical: 4 },
});
