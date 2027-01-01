import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { newestOnly, ownFileAddress, parseAppLink, postPages, receivedLine, type PagePlace } from "@cadenza/app-state";
import { ApiError, type Client, PlainError } from "@cadenza/app-transport";
import type { SharedCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useSourceAway } from "../../app/useWhenBack";
import { errorText, useApp } from "../../context";
import { hostPosts } from "../../lib/hostPosts";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import { PagesBar } from "../artifact/PagesBar";
import { useTitleFocus } from "../../ui/useTitleFocus";
import { PostWebView } from "../artifact/PostWebView";
import { useFilesOut } from "../artifact/useFilesOut";
import { useFullScreen } from "../artifact/useFullScreen";
import { usePostPages } from "../artifact/usePostPages";
import { ScreenBar } from "../settings/ScreenBar";
import { ReportSheet } from "./ReportSheet";
import { LiveText } from "../../ui/spoken";
import { useRemoveReceived } from "./useRemoveReceived";

const NOT_YOURS = "Nothing at this link is shared with you here. If it waits as a share request, accept it in your library first.";
const NO_MARKERS = {};

/** The accepted copy a /s/<slug> link names: the list knows copies by id, so it is found by its link. */
async function readCopy(client: Client, slug: string): Promise<SharedCopy> {
  const { items } = await client.call("shared", { query: {} });
  const item = items.find((i) => {
    const t = i.link ? parseAppLink(i.link) : null;
    return t?.kind === "shared" && t.id === slug;
  });
  if (!item) throw new PlainError(NOT_YOURS);
  return client.call("shared-copy", { params: { id: item.id } });
}

/**
 * The copy the link names, or why there is none. It leaves the screen as soon as its sender takes it back or an admin
 * hides it, and comes back when the admin does.
 */
function useCopy(slug: string) {
  const { client, sync } = useApp();
  const [copy, setCopy] = useState<SharedCopy>();
  const [failure, setFailure] = useState<unknown>();
  const ask = useRef(newestOnly()).current;
  // Empty until the first answer for this link: until then any hidden or taken back copy may be this one.
  const id = useRef("");
  const load = useCallback(() => {
    const newest = ask();
    setFailure(undefined);
    readCopy(client, slug).then(
      (c) => {
        if (!newest()) return;
        id.current = c.item.id;
        // An equal one is not drawn again: the reader keeps their place.
        setCopy((old) => (JSON.stringify(old) === JSON.stringify(c) ? old : c));
      },
      (e: unknown) => {
        if (!newest()) return;
        if (!(e instanceof ApiError && e.offline)) setCopy(undefined);
        setFailure(e);
      },
    );
  }, [client, slug, ask]);
  useEffect(() => {
    id.current = "";
    load();
  }, [load]);
  useEffect(
    () =>
      sync.onChange((e) => {
        if (!e) return load();
        if (e.kind !== "copy.taken_back" && e.kind !== "shared.changed") return;
        if (id.current && e.ref !== id.current) return;
        setCopy(undefined);
        load();
      }),
    [sync, load],
  );
  return { copy, failure, load };
}

/**
 * A copy someone sent you, read-only, with this phone's sign-in: its web page needs a sign-in in the browser, which the
 * app can't give it.
 */
export function SharedCopyScreen(props: { slug: string; /** The page its link names. */ place?: PagePlace; onBack: () => void }) {
  const { colors } = useTheme();
  const { client, serverUrl, viewer, sourceId } = useApp();
  const away = useSourceAway();
  const remove = useRemoveReceived(client, sourceId);
  const { copy, failure, load } = useCopy(props.slug);
  const [reporting, setReporting] = useState(false);
  const full = useFullScreen();
  const around = full.on && styles.hidden;

  const id = copy?.item.id;
  const heading = useTitleFocus(id ?? "");
  const posts = useMemo(() => hostPosts(copy?.content.post, copy?.content.kind, undefined, true), [copy]);
  const pages = usePostPages(full, { id: posts[0]?.id, pages: postPages(copy?.content.post) });
  const { goTo } = pages;
  const { place } = props;
  const postId = posts[0]?.id;
  useEffect(() => {
    if (postId && place) goTo(postId, place, "replace");
  }, [postId, place, goTo]);
  const resolveFile = useCallback(
    async (sha256: string) => ownFileAddress(client, (await client.call("shared-file", { params: { id: id ?? "", sha256 } })).url),
    [client, id],
  );
  const out = useFilesOut(posts[0]?.attachments, resolveFile);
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
            <Title ref={heading} accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
              {copy.content.title || "Untitled"}
            </Title>
            <Text style={[styles.text, { color: colors.muted }]}>{receivedLine(copy.item.from, copy.content.version)} · read-only</Text>
            <LinkButton label={S.sharing.report} danger onPress={() => setReporting(true)} />
            {remove ? (
              <LinkButton
                label={S.sharing.remove}
                danger
                onPress={() => void remove(copy.item.id, copy.content.title).then((gone) => gone && props.onBack())}
              />
            ) : null}
          </View>
          <PostWebView
            serverUrl={serverUrl}
            posts={posts}
            markers={NO_MARKERS}
            resolveFile={resolveFile}
            away={away}
            viewer={viewerJs}
            part={(name) => viewer.part(name)}
            {...out}
            {...pages.viewer}
            full={full.on}
            onFull={full.set}
          />
        </ScrollView>
      )}
      <ReportSheet
        client={client}
        copy={reporting && copy ? { id: copy.item.id, title: copy.content.title, version: copy.content.version } : null}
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
