import { useEffect, useRef, useState } from "react";
import { setAppBadge } from "../native/badge";
import { badgeFor } from "./badge";
import { StyleSheet, View, useWindowDimensions } from "react-native";
import * as Clipboard from "expo-clipboard";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { EMPTY_FILTER, webUrl, type AddressPlace } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useFolds } from "../../modules/cadenza-fold";
import { AccessSheet } from "../features/artifact/AccessSheet";
import { ArtifactScreen } from "../features/artifact/ArtifactScreen";
import { ShareSheet } from "../features/artifact/ShareSheet";
import { OpenFileSheet } from "../features/fileshare/OpenFileSheet";
import { PairSheet } from "../features/settings/PairSheet";
import { PlaceSheet } from "../features/place/PlaceSheet";
import { CreateSheet, SHEET_GONE_MS } from "../features/library/CreateSheet";
import { LibraryMenuSheet } from "../features/library/LibraryMenuSheet";
import { LibraryScreen } from "../features/library/LibraryScreen";
import { OpenLinkSheet } from "../features/links/OpenLinkSheet";
import { UploadSheet, type PendingUpload } from "../features/upload/UploadSheet";
import { sidebarFor } from "../lib/fold";
import { errorText } from "../context";
import { placesOf, startPlace } from "../lib/newPlace";
import type { ReadingPlace } from "../lib/readingPlace";
import { pickFiles } from "../native/files";
import { savedPlace } from "../native/newPlace";
import { notePrefs } from "../native/notePrefs";
import { PHONE } from "../lib/notes/store";
import { pickMedia } from "../native/photos";
import { useTheme } from "../theme";
import { EdgeSwipe, useWideSwipe } from "../ui/EdgeSwipe";
import { TemplateSheet } from "../features/templates/TemplateSheet";
import { useTemplateSources } from "../features/templates/useTemplateSources";
import { AppBar } from "./AppBar";
import { SourceScope, useLibrary, useShell } from "./shell";
import { UpdateNotice } from "./UpdateNotice";
import { useLinkOpener } from "./useLinkOpener";

type NewThing = "canvas" | "file" | "template";

function useSidebar() {
  const { width } = useWindowDimensions();
  const insets = useSafeAreaInsets();
  return sidebarFor(insets.left, width - insets.left - insets.right, useFolds());
}

/** The library or an artifact; on a Fold or tablet the library can also show as a sidebar beside the artifact. */
export function Home(props: {
  open: { source: string; id: string; at?: AddressPlace; version?: number; place?: ReadingPlace } | null;
  upload: PendingUpload | null;
  setUpload: (u: PendingUpload | null) => void;
}) {
  const { colors } = useTheme();
  const shell = useShell();
  const { sources, nav, toast } = shell;
  const lib = useLibrary();
  const [sheet, setSheet] = useState<"create" | "menu" | "link" | "file" | "template" | null>(null);
  const [access, setAccess] = useState<{ source: string; id: string } | null>(null);
  /** What waits for the phone's question where it goes. */
  const [asking, setAsking] = useState<NewThing | null>(null);
  const [fileTo, setFileTo] = useState<string>();
  const [pairing, setPairing] = useState(false);
  const [share, setShare] = useState<{ source: string; id: string; title: string; kind: string } | null>(null);
  useEffect(() => {
    setShare(null);
    setAccess(null);
  }, [props.open?.source, props.open?.id]);
  const [shown, setShown] = useState(false);
  const [full, setFull] = useState(false);
  // The full library unmounts while an artifact is open; Back puts it where it was.
  const libraryScroll = useRef({ current: 0 }).current;
  const links = useLinkOpener();
  const side = useSidebar();
  const needsYou = lib.libs.reduce((n, l) => n + (l.counts?.needs_you ?? 0), 0);
  const badge = badgeFor(lib.allLibs);
  useEffect(() => {
    if (badge !== null) setAppBadge(badge);
  }, [badge]);

  const copyLink = (source: string, id: string) => {
    const s = sources.conns[source]?.source;
    if (!s) return;
    const link = webUrl({ kind: "artifact", origin: new URL(s.url).origin, id });
    void Clipboard.setStringAsync(link).then(
      () => toast(S.toast.copied),
      (e: unknown) => toast(errorText(e, "Couldn't copy the link. Try again.")),
    );
  };
  const templateSources = useTemplateSources(sources, sheet === "create");
  const firstSignedIn = placesOf(sources)[0]?.id;
  const make = (what: NewThing, source: string) => {
    if (what === "canvas") return nav({ type: "push", screen: { name: "canvas", source } });
    setFileTo(source);
    setSheet(what);
  };
  const makeNew = async (what: NewThing) => {
    // A note needs no source: without one, or when the person keeps new notes here, it starts on this phone.
    if (what === "canvas" && (!firstSignedIn || (await notePrefs.flag("notesOnPhone")))) return make(what, PHONE);
    const at = startPlace(
      what === "template" ? { list: templateSources, conns: sources.conns } : sources,
      await savedPlace(),
      what === "canvas",
    );
    if (at) make(what, at);
    else setAsking(what);
  };
  const addMedia = (from: "camera" | "library") =>
    void pickMedia(from).then(
      (m) => (m.files.length || m.photos.length) && props.setUpload(m),
      (e: unknown) => toast(errorText(e, "Couldn't add photos or videos. Try again.")),
    );
  const library = (sidebar: boolean) => (
    <LibraryScreen
      sidebar={sidebar}
      scroll={sidebar ? undefined : libraryScroll}
      selected={props.open}
      onOpen={(source, id, post) => nav({ type: "open", source, id, ...(post ? { at: { post } } : {}) })}
      onOpenLink={(t) => void links.open(t)}
      onSignIn={(id) => nav({ type: "push", screen: { name: "add-source", url: sources.conns[id]?.source.url, trusted: true } })}
      menu={{
        copyLink,
        access: (source, id) => setAccess({ source, id }),
        share: (source, id, title, kind) => setShare({ source, id, title, kind }),
      }}
    />
  );
  const sidebar = side.canShow ? { shown, toggle: () => setShown((s) => !s), needsYou } : undefined;
  const swipeOpen = () => (side.canShow ? setShown(true) : nav({ type: "pop" }));
  const wideSwipe = useWideSwipe(swipeOpen);

  let body;
  if (!props.open) {
    body = (
      <View style={styles.fill}>
        <AppBar onAdd={() => setSheet("create")} onMore={() => setSheet("menu")} onNote={() => void makeNew("canvas")} />
        {sources.updateFor && shell.dismissUpdate ? (
          <UpdateNotice sourceName={sources.updateFor.name} onDismiss={shell.dismissUpdate} />
        ) : null}
        {library(false)}
      </View>
    );
  } else {
    const o = props.open;
    const name = (sources.list?.length ?? 0) > 1 ? sources.conns[o.source]?.source.name : undefined;
    const artifact = (
      <SourceScope sourceId={o.source}>
        <ArtifactScreen
          key={`${o.source}/${o.id}/${o.version ?? ""}`}
          id={o.id}
          sourceName={name}
          at={o.at ?? o.version}
          place={o.place}
          onFullScreen={setFull}
          bar={{ onBack: () => nav({ type: "pop" }), sidebar }}
        />
      </SourceScope>
    );
    const split = side.canShow && shown;
    body = (
      <View style={[styles.fill, split && styles.row]} {...(side.canShow && !split && !full ? wideSwipe.panHandlers : {})}>
        {split ? (
          <>
            <View
              testID="sidebar"
              accessibilityElementsHidden={full}
              importantForAccessibility={full ? "no-hide-descendants" : "auto"}
              style={[{ width: side.width, borderRightColor: colors.line }, styles.side]}
            >
              {library(true)}
            </View>
            {side.gap ? <View style={{ width: side.gap }} /> : null}
          </>
        ) : null}
        {/* The artifact keeps one parent so toggling the sidebar or folding does not remount it and lose input. */}
        <View testID="artifact-pane" style={[styles.fill, full && StyleSheet.absoluteFill]}>
          {artifact}
        </View>
        {side.canShow || full ? null : <EdgeSwipe onSwipe={swipeOpen} />}
      </View>
    );
  }

  return (
    <View style={[styles.fill, { backgroundColor: colors.bg }]}>
      {body}
      <CreateSheet
        visible={sheet === "create"}
        onClose={() => setSheet(null)}
        onTemplate={templateSources.length ? () => void makeNew("template") : undefined}
        onCanvas={() => void makeNew("canvas")}
        onCamera={() => addMedia("camera")}
        onLibrary={() => addMedia("library")}
        onFiles={() =>
          void pickFiles().then(
            (files) => files.length && props.setUpload({ files }),
            (e: unknown) => toast(errorText(e, "Couldn't add the files. Try again.")),
          )
        }
        onLink={() => setSheet("link")}
        onOpenFile={firstSignedIn ? () => void makeNew("file") : undefined}
      />
      <LibraryMenuSheet
        visible={sheet === "menu"}
        onClose={() => setSheet(null)}
        appearance={shell.appearance}
        onAppearance={shell.setAppearance}
        look={shell.look}
        onLook={shell.setLook}
        onSettings={() => nav({ type: "push", screen: { name: "settings" } })}
        onSources={() => nav({ type: "push", screen: { name: "sources" } })}
        sources={(sources.list ?? []).map((x) => ({
          id: x.id,
          name: x.name,
          sub: [new URL(x.url).host, sources.modes?.[x.id], sources.conns[x.id]?.signedIn ? "" : "Signed out"].filter(Boolean).join(" · "),
          signedIn: !!sources.conns[x.id]?.signedIn,
        }))}
        onAddSource={() => nav({ type: "push", screen: { name: "add-source" } })}
        onSignIn={(id) => nav({ type: "push", screen: { name: "add-source", url: sources.conns[id]?.source.url, trusted: true } })}
        onPair={firstSignedIn ? () => setPairing(true) : undefined}
        onArchived={() => void sources.library.setFilter({ ...EMPTY_FILTER, also: ["archived"] })}
      />
      {firstSignedIn ? (
        <SourceScope sourceId={firstSignedIn}>
          <PairSheet visible={pairing} onClose={() => setPairing(false)} chooseSource />
        </SourceScope>
      ) : null}
      <OpenLinkSheet
        visible={sheet === "link"}
        message={links.message}
        onOpen={(t) => links.open(t) && setSheet(null)}
        onClose={() => {
          links.clear();
          setSheet(null);
        }}
      />
      <UploadSheet
        pending={props.upload}
        onClose={() => props.setUpload(null)}
        onDone={(source, id) => {
          props.setUpload(null);
          sources.library.returned(source, id);
          nav({ type: "open", source, id });
        }}
      />
      <PlaceSheet
        visible={asking !== null}
        places={asking === "template" ? templateSources : undefined}
        onClose={() => setAsking(null)}
        onPhone={
          asking === "canvas"
            ? () => {
                setAsking(null);
                make("canvas", PHONE);
              }
            : undefined
        }
        onPlace={(source) => {
          const what = asking;
          setAsking(null);
          if (what === "canvas") make(what, source);
          // iOS won't show a sheet while another is still sliding away.
          else if (what) setTimeout(() => make(what, source), SHEET_GONE_MS);
        }}
      />
      {sheet === "template" && fileTo && templateSources.some((s) => s.id === fileTo) ? (
        <SourceScope sourceId={fileTo} key={fileTo}>
          <TemplateSheet places={templateSources} onSource={setFileTo} onClose={() => setSheet(null)} />
        </SourceScope>
      ) : null}
      {fileTo ? (
        <SourceScope sourceId={fileTo}>
          <OpenFileSheet visible={sheet === "file"} onClose={() => setSheet(null)} onSource={setFileTo} />
        </SourceScope>
      ) : null}
      {share ? (
        <SourceScope sourceId={share.source}>
          <ShareSheet
            id={share.id}
            title={share.title}
            kind={share.kind}
            onAgents={() => {
              setShare(null);
              setAccess({ source: share.source, id: share.id });
            }}
            onClose={() => setShare(null)}
          />
        </SourceScope>
      ) : null}
      {access ? (
        <SourceScope sourceId={access.source}>
          <AccessSheet id={access.id} onClose={() => setAccess(null)} />
        </SourceScope>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  row: { flex: 1, flexDirection: "row" },
  side: { borderRightWidth: StyleSheet.hairlineWidth },
});
