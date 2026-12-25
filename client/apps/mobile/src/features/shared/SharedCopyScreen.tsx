import { useCallback, useEffect, useMemo, useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { parseAppLink, personLabel, postPages, type PagePlace } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { SharedCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import type { HostPost } from "../../lib/bridge";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";
import { PagesBar } from "../artifact/PagesBar";
import { useTitleFocus } from "../../ui/useTitleFocus";
import { PostWebView } from "../artifact/PostWebView";
import { useFullScreen } from "../artifact/useFullScreen";
import { usePostPages } from "../artifact/usePostPages";
import { ScreenBar } from "../settings/ScreenBar";
import { ReportSheet } from "./ReportSheet";
import { LiveText } from "../../ui/spoken";

const NOT_YOURS = "Nothing at this link is shared with you here. If it waits as a share request, accept it in your library first.";
const NO_MARKERS = {};

/** The accepted copy a /s/<slug> link names: the list knows copies by id, so it is found by its link. */
async function readCopy(client: Client, slug: string): Promise<SharedCopy> {
  const { items } = await client.call("shared", { query: {} });
  const item = items.find((i) => {
    const t = i.link ? parseAppLink(i.link) : null;
    return t?.kind === "shared" && t.id === slug;
  });
  if (!item) throw new Error(NOT_YOURS);
  return client.call("shared-copy", { params: { id: item.id } });
}

/**
 * A copy someone sent you, read-only, with this phone's sign-in: its web page needs a sign-in in the browser, which the
 * app can't give it.
 */
export function SharedCopyScreen(props: { slug: string; /** The page its link names. */ place?: PagePlace; onBack: () => void }) {
  const { colors } = useTheme();
  const { client, serverUrl, viewer } = useApp();
  const [copy, setCopy] = useState<SharedCopy>();
  const [failure, setFailure] = useState<unknown>();
  const [reporting, setReporting] = useState(false);
  const full = useFullScreen();
  const around = full.on && styles.hidden;
  const load = useCallback(() => {
    setFailure(undefined);
    readCopy(client, props.slug).then(setCopy, setFailure);
  }, [client, props.slug]);
  useEffect(load, [load]);

  const id = copy?.item.id;
  const heading = useTitleFocus(id ?? "");
  const posts = useMemo<HostPost[]>(() => {
    const p = copy?.content.post;
    return p ? [{ id: p.id, title: p.title, summary_html: p.summary_html, attachments: p.attachments }] : [];
  }, [copy]);
  const pages = usePostPages(full, { id: posts[0]?.id, pages: postPages(copy?.content.post) });
  const { goTo } = pages;
  const { place } = props;
  const postId = posts[0]?.id;
  useEffect(() => {
    if (postId && place) goTo(postId, place, "replace");
  }, [postId, place, goTo]);
  const resolveFile = async (sha256: string) => (await client.call("shared-file", { params: { id: id ?? "", sha256 } })).url;
  const viewerJs = useCallback(() => viewer.get(), [viewer]);
  return (
    <View style={[styles.fill, { backgroundColor: colors.bg }]}>
      <View style={around}>
        <ScreenBar title="" onBack={pages.bar(props.onBack).onBack} />
        <PagesBar nav={pages.nav} />
      </View>
      {!copy ? (
        <View style={styles.note}>
          <LiveText style={[styles.text, { color: failure ? colors.danger : colors.muted }]}>
            {failure ? errorText(failure) : "Loading…"}
          </LiveText>
          {failure ? <Button title="Try again" onPress={load} /> : null}
        </View>
      ) : (
        <ScrollView
          ref={full.scroll}
          testID="shared-copy"
          style={styles.fill}
          contentContainerStyle={full.on ? styles.whole : styles.content}
          scrollEnabled={!full.on}
          onScroll={(e) => pages.onScroll(e.nativeEvent.contentOffset.y)}
          scrollEventThrottle={64}
          onContentSizeChange={pages.onContentSizeChange}
        >
          <View style={[styles.head, around]}>
            <Text ref={heading} accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
              {copy.content.title || "Untitled"}
            </Text>
            <Text style={[styles.text, { color: colors.muted }]}>
              From {personLabel(copy.item.from)} · Read-only · v{copy.content.version}
            </Text>
            <LinkButton label={S.sharing.report} danger onPress={() => setReporting(true)} />
          </View>
          <PostWebView
            serverUrl={serverUrl}
            posts={posts}
            markers={NO_MARKERS}
            resolveFile={resolveFile}
            viewer={viewerJs}
            part={(name) => viewer.part(name)}
            {...pages.viewer}
            full={full.on}
            onFull={full.set}
          />
        </ScrollView>
      )}
      <ReportSheet
        client={client}
        copy={reporting && copy ? { id: copy.item.id, title: copy.content.title } : null}
        onClose={() => setReporting(false)}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  hidden: { display: "none" },
  whole: { flexGrow: 1 },
  content: { paddingBottom: 40 },
  head: { paddingHorizontal: 16, paddingTop: 6 },
  note: { padding: 16, gap: 12 },
  title: { fontFamily: MONO, fontSize: 30, lineHeight: 36, fontWeight: "700", letterSpacing: -0.6, marginTop: 8 },
  text: { fontFamily: MONO, fontSize: 13, lineHeight: 23, marginTop: 4 },
});
