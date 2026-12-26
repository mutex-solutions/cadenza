import { useEffect, useRef, useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { attachFiles, noteStatusWords, sharpChoice, uploadProblem } from "@cadenza/app-state";
import { uploadFiles, type Client, type SyncEngine, type UploadItem } from "@cadenza/app-transport";
import type { NoteSelection } from "@cadenza/note-editor/phone";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import type { KeptFiles } from "../../lib/kept/files";
import { moveToSource } from "../../lib/notes/move";
import type { SessionState } from "../../lib/notes/session";
import { PHONE, type LocalVersion } from "../../lib/notes/store";
import { pickFiles, readFiles } from "../../native/files";
import { notePrefs, useNoteFlag } from "../../native/notePrefs";
import { pickPhotos } from "../../native/photos";
import { MONO, useTheme } from "../../theme";
import { AboveKeyboard } from "../../ui/AboveKeyboard";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { IconButton } from "../../ui/IconButton";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Text } from "../../ui/Text";
import { useSpokenOnIOS } from "../../ui/spoken";
import { useKeyboardCover } from "../../ui/useKeyboardHeight";
import { AccessSheet } from "../artifact/AccessSheet";
import { NotePlace } from "./NotePlace";
import { NoteEditorView, type NoteEditorHandle } from "./NoteEditorView";
import { LocalVersionsSheet, MoveNoteSheet, NoteMenuSheet } from "./NoteSheets";
import { NoteStrips } from "./NoteStrips";
import { NoteToolbar } from "./NoteToolbar";
import { NoteWho } from "./NoteWho";
import { notes } from "./notes";
import { sourceLink } from "./sourceLink";
import { useNote, type NoteAt } from "./useNote";
import { usePictures } from "./usePictures";

/** The source a note lives on, as its page needs it. */
export interface NotePlace {
  id: string;
  name: string;
  client: Client;
  sync: SyncEngine;
  /** The source's files on this phone, for the pictures in the note. */
  files?: Pick<KeptFiles, "picture">;
}

const isBlank = (t: { title: string; body: string; files: readonly unknown[] }) => !t.title.trim() && !t.body.trim() && !t.files.length;

/** Whether the page is a new, empty one, and what stands over it. Nothing was written there yet, so nothing is saved. */
function headOf(state: SessionState | undefined, at: NoteAt): { blank: boolean; status: string } {
  if (!state) return { blank: false, status: "" };
  const blank = !state.artifactId && !at.draftId && !at.noteKey && isBlank(state.text);
  const settled = state.status === "saved" || state.status === "onPhone";
  return { blank, status: blank && settled ? "" : noteStatusWords[state.status] };
}

/** Who is signed in to each source as Move is pressed: whoever signs in while it waits is somebody else. */
const signedInNow = (ids: string[]) => new Map(ids.map((id) => [id, notes.of(id).samePerson()]));

/** True while the person has to hear, once, that agents read notes as they are written (access level Everything). */
function useEverythingNotice(place: NotePlace | undefined): [boolean, () => void] {
  const [seen, setSeen] = useNoteFlag("notesNoticeSeen");
  const [everything, setEverything] = useState(false);
  useEffect(() => {
    if (!place || seen !== false) return undefined;
    let live = true;
    void place.client.call("access").then(
      (a) => live && setEverything(a.level >= 4),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [place, seen]);
  return [seen === false && everything, () => setSeen(true)];
}

/**
 * A note: one full page to write on. It saves itself, on the phone first, and has no Publish. `place` is absent for
 * a note that lives on this phone only.
 */
export function NoteScreen(props: { at: NoteAt; place?: NotePlace }) {
  const { colors } = useTheme();
  const { nav, toast, sources } = useShell();
  const { place } = props;
  const editor = useRef<NoteEditorHandle>(null);
  const n = useNote(props.at, place, editor, () => toast("Your last changes could not be written to this phone."));
  const { state } = n;
  const keyboardUp = useKeyboardCover() > 0;
  const [sel, setSel] = useState<NoteSelection>();
  const [sheet, setSheet] = useState<"menu" | "move" | "versions" | "access" | "delete" | null>(null);
  const [busy, setBusy] = useState(false);
  const [moving, setMoving] = useState(false);
  const [problem, setProblem] = useState("");
  const [attaching, setAttaching] = useState(0);
  const [vim, setVim] = useNoteFlag("notesVim");
  const [hardware, setHardware] = useNoteFlag("hardwareKeyboard");
  const [versions, setVersions] = useState<LocalVersion[]>([]);
  const [notice, noticeSeen] = useEverythingNotice(place);

  const pictures = usePictures(place?.files, n.files);

  const back = () => nav({ type: "pop" });

  async function attach(get: () => Promise<UploadItem[]>) {
    if (!place) return;
    setProblem("");
    try {
      const items = await get();
      const bad = items.map((i) => uploadProblem({ name: i.name, type: i.type, size: i.data.size })).find(Boolean);
      const ok = items.filter((i) => !uploadProblem({ name: i.name, type: i.type, size: i.data.size }));
      if (bad) setProblem(bad);
      if (!ok.length) return;
      setAttaching((c) => c + ok.length);
      try {
        const refs = await uploadFiles(place.client, ok);
        n.setFiles(attachFiles(n.session.current?.state.text.files ?? [], refs));
        for (const r of refs) if (r.type.startsWith("image/")) editor.current?.picture(r.name);
      } finally {
        setAttaching((c) => c - ok.length);
      }
    } catch (e) {
      setProblem(errorText(e));
    }
  }

  async function move(sourceId: string, onlyYou: boolean) {
    const key = n.key.current;
    const session = n.session.current;
    if (!key || !session || moving) return;
    const nameOf = (place: string) => sources.conns[place]?.source.name ?? "the source";
    const still = signedInNow(Object.keys(sources.conns));
    // Nobody types into a note while it is on its way.
    setMoving(true);
    const left = await moveToSource(
      key,
      { place: sourceId, onlyYou },
      {
        from: notes.of(PHONE),
        at: (place) => notes.of(place),
        settle: () => session.flush(),
        nameOf,
        link(to, state) {
          const conn = sources.conns[to.place];
          const same = still.get(to.place);
          if (!conn || !same) return undefined;
          const source = { id: to.place, name: nameOf(to.place), client: conn.client };
          return sourceLink(source, state ? { state } : { onlyYou: to.onlyYou }, same);
        },
      },
    )
      .then((said) => {
        session.gone();
        return said;
      })
      .finally(() => setMoving(false));
    toast(left ?? `Moved to ${nameOf(sourceId)}.`);
    // The person may have left the note meanwhile: then no page is replaced.
    if (n.session.current !== session) return;
    setSheet(null);
    nav({ type: "replace", screen: { name: "canvas", source: sourceId, note: key } });
  }

  async function remove() {
    const key = n.key.current;
    if (!key) return;
    n.session.current?.gone();
    await notes.of(PHONE).remove(key);
    setSheet(null);
    back();
  }

  async function openVersions() {
    const key = n.key.current;
    const record = key ? await notes.of(PHONE).get(key) : undefined;
    setVersions(record?.versions ?? []);
    setSheet("versions");
  }

  async function choose(f: (() => Promise<void>) | undefined) {
    setBusy(true);
    await f?.();
    setBusy(false);
  }

  const { blank, status } = headOf(state, props.at);
  useSpokenOnIOS(status);
  const failed = state?.status === "failed";
  const readOnly = busy || moving || !!state?.old;
  return (
    <AboveKeyboard>
      <View style={[styles.nav, { borderBottomColor: colors.line }]}>
        <IconButton icon="back" label="Back" onPress={back} testID="note-back" />
        <Pressable
          testID="note-status"
          accessibilityRole={failed ? "button" : "text"}
          accessibilityLabel={status}
          accessibilityLiveRegion="polite"
          disabled={!failed}
          onPress={() => n.session.current?.retry()}
          style={styles.status}
        >
          <Text style={[styles.statusText, { color: failed ? colors.danger : colors.muted }]}>{status}</Text>
        </Pressable>
        <IconButton icon="dots" label="More" onPress={() => setSheet("menu")} testID="note-more" />
      </View>
      <View style={styles.meta}>
        <NotePlace
          place={props.at.place}
          name={place?.name}
          empty={!!state?.loaded && blank}
          disabled={busy || moving}
          onMove={n.local && state?.loaded && !isBlank(state.text) ? () => setSheet("move") : undefined}
        />
        <Text style={[styles.metaText, { color: colors.muted }]}>·</Text>
        <NoteWho place={place} artifactId={state?.artifactId} onOpen={() => setSheet("access")} />
      </View>
      {state ? (
        <NoteStrips
          state={state}
          busy={busy}
          onShowVersion={(version) =>
            // On top of the note, so Back returns to the writing.
            state.artifactId &&
            place &&
            nav({ type: "push", screen: { name: "artifact", source: place.id, id: state.artifactId, version } })
          }
          onDismissStrip={() => n.session.current?.dismissStrip()}
          onUseOld={() => void choose(() => n.session.current?.useOld() ?? Promise.resolve())}
          onDiscardOld={() => void choose(() => n.session.current?.discardOld() ?? Promise.resolve())}
          notice={
            notice
              ? {
                  onOk: noticeSeen,
                  onOnlyYou: () => {
                    void notePrefs.setStart("owner");
                    noticeSeen();
                    toast("New notes start as Only you. This canvas stays as it is.");
                  },
                }
              : undefined
          }
        />
      ) : null}
      {state?.error || problem ? (
        <View style={styles.problem}>
          <Note tone="error" testID="note-error">
            {problem || state?.error}
          </Note>
        </View>
      ) : null}
      {n.opening !== undefined ? (
        <NoteEditorView
          ref={editor}
          text={n.opening}
          readOnly={readOnly}
          vim={!!vim && !!hardware}
          pictures={pictures}
          onText={(text) => n.typed(text)}
          onSelection={setSel}
          onHardwareKeyboard={() => setHardware(true)}
          onVimCommand={(c) => (c === "leave" ? back() : void n.session.current?.keep())}
        />
      ) : (
        <View style={styles.wait}>
          {state?.error ? (
            <LinkButton label="Try again" onPress={() => n.session.current?.retry()} testID="note-retry" />
          ) : (
            <Text style={[styles.metaText, { color: colors.muted }]}>Loading…</Text>
          )}
        </View>
      )}
      {n.files.length || attaching ? (
        <View style={[styles.files, { borderTopColor: colors.line }]}>
          {n.files.map((f) => (
            <View key={f.sha256} style={[styles.file, { borderColor: colors.line, backgroundColor: colors.sheet2 }]}>
              <Text numberOfLines={1} style={[styles.fileName, { color: colors.text }]}>
                {f.name}
              </Text>
              <LinkButton
                label="Remove"
                accessibilityLabel={`Remove ${f.name}`}
                disabled={readOnly}
                onPress={() => n.setFiles(n.files.filter((x) => x.sha256 !== f.sha256))}
              />
            </View>
          ))}
          {attaching ? <Text style={[styles.metaText, { color: colors.muted }]}>Uploading {attaching}…</Text> : null}
        </View>
      ) : null}
      <NoteToolbar
        task={sel?.task ?? null}
        disabled={readOnly || n.opening === undefined}
        keyboardUp={keyboardUp}
        onAction={(a) => editor.current?.act(a)}
        onPhoto={place ? () => void attach(() => pickPhotos("camera", sharpChoice(place.client))) : undefined}
        onAttach={place ? () => void attach(async () => readFiles(await pickFiles(), sharpChoice(place.client))) : undefined}
      />
      <NoteMenuSheet
        visible={sheet === "menu"}
        onClose={() => setSheet(null)}
        onFind={() => editor.current?.act("find")}
        onMove={n.local && state?.loaded ? () => setSheet("move") : undefined}
        onVersions={n.local ? () => void openVersions() : undefined}
        onAccess={state?.artifactId ? () => setSheet("access") : undefined}
        onOpen={place && state?.artifactId ? () => nav({ type: "open", source: place.id, id: state.artifactId ?? "" }) : undefined}
        onDelete={n.local && state?.loaded ? () => setSheet("delete") : undefined}
        vim={hardware ? { on: !!vim, set: setVim } : undefined}
      />
      <ConfirmSheet
        visible={sheet === "delete"}
        title="Delete this canvas?"
        message="It is only on this phone. Its earlier texts go too. This can't be undone."
        confirmLabel="Delete"
        cancelLabel="Keep"
        danger
        onConfirm={() => void remove()}
        onCancel={() => setSheet(null)}
      />
      <MoveNoteSheet visible={sheet === "move"} onClose={() => setSheet(null)} onMove={move} />
      <LocalVersionsSheet
        visible={sheet === "versions"}
        onClose={() => setSheet(null)}
        versions={versions}
        now={Date.now()}
        onPutBack={(text) => void n.session.current?.putBack(text)}
      />
      {place && sheet === "access" ? <AccessSheet id={state?.artifactId ?? null} onClose={() => setSheet(null)} /> : null}
    </AboveKeyboard>
  );
}

const styles = StyleSheet.create({
  nav: { flexDirection: "row", alignItems: "center", minHeight: 48, paddingHorizontal: 4, borderBottomWidth: StyleSheet.hairlineWidth },
  status: { flex: 1, minHeight: 44, alignItems: "center", justifyContent: "center" },
  statusText: { fontFamily: MONO, fontSize: 13 },
  meta: { flexDirection: "row", alignItems: "center", gap: 6, paddingHorizontal: 16, minHeight: 32 },
  metaText: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  problem: { paddingHorizontal: 12, paddingBottom: 6 },
  wait: { flex: 1, alignItems: "center", justifyContent: "center" },
  files: { paddingHorizontal: 12, paddingVertical: 6, gap: 6, borderTopWidth: StyleSheet.hairlineWidth },
  file: { flexDirection: "row", alignItems: "center", gap: 8, borderWidth: 1, borderRadius: 10, paddingLeft: 10, minHeight: 40 },
  fileName: { flex: 1, fontFamily: MONO, fontSize: 13, fontWeight: "600" },
});
