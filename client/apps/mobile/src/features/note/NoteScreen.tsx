import { useCallback, useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { Pressable, ScrollView, StyleSheet, View } from "react-native";
import { attachFiles, notAdded, noteStatusWords, roomFor, sharpChoice, showDeleted, uploadProblem, uploadTo } from "@cadenza/app-state";
import type { Client, SyncEngine, UploadItem } from "@cadenza/app-transport";
import type { NoteSelection } from "@cadenza/note-editor/phone";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import type { KeptFiles } from "../../lib/kept/files";
import { deleteNote } from "../../lib/notes/remove";
import type { SessionState } from "../../lib/notes/sessionState";
import { PHONE, type LocalVersion } from "../../lib/notes/store";
import { pickFiles, readFiles } from "../../native/files";
import { notePrefs, useNoteFlag } from "../../native/notePrefs";
import { pickPhotos } from "../../native/photos";
import { MONO, useTheme } from "../../theme";
import { AboveKeyboard } from "../../ui/AboveKeyboard";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { IconButton } from "../../ui/IconButton";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";
import { notRead, useSpokenOnIOS } from "../../ui/spoken";
import { AccessSheet } from "../artifact/AccessSheet";
import { NotePlace } from "./NotePlace";
import { NoteEditorView, type NoteEditorHandle } from "./NoteEditorView";
import { LocalVersionsSheet, MoveNoteSheet, NoteMenuSheet } from "./NoteSheets";
import { NoteFiles } from "./NoteFiles";
import { NoteStrips } from "./NoteStrips";
import { NoteToolbar } from "./NoteToolbar";
import { NoteWho } from "./NoteWho";
import { NoteLeaving } from "./NoteLeaving";
import { NoteProblem } from "./NoteProblem";
import { MentionCard } from "../sharing/MentionCard";
import { MentionQuestions } from "../sharing/MentionQuestions";
import { useNoteMentions } from "../sharing/useMentions";
import { SharedNoteHeading } from "./SharedNoteHeading";
import { notes } from "./notes";
import { useMoveNote } from "./useMoveNote";
import { useNote, type NoteAt } from "./useNote";
import { textFirst, useNoteRoom } from "./useNoteRoom";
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

/** True while the person has to hear, once, that agents read notes as they are written (access level Everything). */
function useEverythingNotice(place: NotePlace | undefined): [boolean, () => void] {
  const [seen, setSeen] = useNoteFlag("notesNoticeSeen");
  const [everything, setEverything] = useState(false);
  useEffect(() => {
    if (!place || seen !== false) return undefined;
    let live = true;
    void place.client.call("access").then(
      // A new note that is Only you is read by nobody.
      async (a) => {
        const open = a.level >= 4 && (await notePrefs.start()) === "level";
        if (live) setEverything(open);
      },
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [place, seen]);
  return [seen === false && everything, () => setSeen(true)];
}

function useAttachments(place: NotePlace | undefined, n: ReturnType<typeof useNote>, editor: RefObject<NoteEditorHandle | null>) {
  const [problem, setProblem] = useState("");
  const [attaching, setAttaching] = useState(0);
  async function attach(get: () => Promise<UploadItem[]>) {
    if (!place) return;
    setProblem("");
    try {
      const items = await get();
      const current = n.session.current;
      if (!current || current.state.closed) return;
      const problemOf = (i: UploadItem) =>
        current.state.owner && !["image/webp", "image/jpeg", "image/png"].includes(i.type)
          ? "Only pictures can be added to someone else's note."
          : uploadProblem({ name: i.name, type: i.type, size: i.data.size });
      const bad = items.map(problemOf).find(Boolean);
      const good = items.filter((i) => !problemOf(i));
      const { fit: ok, over } = roomFor(current.state.text.files.length, good);
      setProblem([bad, over].filter(Boolean).join(" "));
      if (!ok.length) return;
      setAttaching((c) => c + ok.length);
      try {
        const up = await uploadTo(place.client, ok);
        if (current !== n.session.current || current.state.closed) return;
        // Others may have come in while these went up.
        const existing = current.state.text.files;
        const { fit: refs, over: late } = roomFor(existing.length, up);
        if (late) setProblem([late, over].filter(Boolean).join(" "));
        const files = attachFiles(existing, refs);
        n.setFiles(files);
        for (const r of files.slice(existing.length)) if (r.type.startsWith("image/")) editor.current?.picture(r.name);
      } catch (e) {
        throw notAdded(e, ok, place.sync.getState().connection === "offline");
      } finally {
        setAttaching((c) => c - ok.length);
      }
    } catch (e) {
      setProblem(errorText(e));
    }
  }

  const pictures = usePictures(place?.files, n.files, n.state?.owner && n.state.artifactId, n.state?.owner && n.state.version);
  return { problem, attaching, attach, pictures };
}

function useLocalVersions(keyRef: ReturnType<typeof useNote>["key"], show: () => void) {
  const [versions, setVersions] = useState<LocalVersion[]>([]);
  async function openVersions() {
    const key = keyRef.current;
    const record = key ? await notes.of(PHONE).get(key) : undefined;
    setVersions(record?.versions ?? []);
    show();
  }

  return { versions, openVersions };
}

function useVersionChoice() {
  const [busy, setBusy] = useState(false);
  async function choose(f: (() => Promise<void>) | undefined) {
    setBusy(true);
    await f?.();
    setBusy(false);
  }

  return { busy, choose };
}

type Here = Pick<NoteSelection, "task" | "bold" | "italic">;

/** What the toolbar shows of the caret's place. Most moves of the caret change none of it, and then nothing is drawn. */
function useHere(): [Here, (selection: Here) => void] {
  const [here, setHere] = useState<Here>({ task: null });
  const last = useRef(here);
  const move = useCallback(({ task, bold, italic }: Here) => {
    const was = last.current;
    if (task === was.task && bold === was.bold && italic === was.italic) return;
    last.current = { task, bold, italic };
    setHere(last.current);
  }, []);
  return [here, move];
}

/** Where the note is kept, and the way to try again when it could not be sent. */
function NoteStatus(props: { status: string; failed: boolean; notSaved: boolean; onRetry: () => void }) {
  const { colors } = useTheme();
  const { status, failed } = props;
  return (
    <Pressable
      testID="note-status"
      accessible={!!status}
      accessibilityRole={failed ? "button" : "text"}
      accessibilityLabel={status}
      accessibilityLiveRegion="polite"
      // Not disabled when there is nothing to press: it would be read as dimmed, and it is only a text.
      focusable={failed}
      onPress={failed ? props.onRetry : undefined}
      style={styles.status}
    >
      <Text style={[styles.statusText, { color: props.notSaved ? colors.danger : colors.muted }]}>{status}</Text>
    </Pressable>
  );
}

/**
 * A note: one full page to write on. It saves itself, on the phone first, and has no Publish. `place` is absent for
 * a note that lives on this phone only.
 */
export function NoteScreen(props: { at: NoteAt; place?: NotePlace }) {
  const { colors } = useTheme();
  const { nav, toast } = useShell();
  const moveNote = useMoveNote();
  const { place } = props;
  const editor = useRef<NoteEditorHandle>(null);
  const n = useNote(props.at, place, editor, () => toast("Your last changes could not be written to this phone."));
  const { state } = n;
  const mentions = useNoteMentions(place, state?.closed ? undefined : state?.artifactId);
  const [here, setHere] = useHere();
  const [sheet, setSheet] = useState<"menu" | "move" | "versions" | "access" | "delete" | null>(null);
  const [agentAccess, setAgentAccess] = useState<string>();
  const { busy, choose } = useVersionChoice();
  const [moving, setMoving] = useState(false);
  const { problem, attaching, attach, pictures } = useAttachments(place, n, editor);
  const { keyboardUp, low, spare, oneLine, measure } = useNoteRoom(n.files.length, !!attaching);
  const [vim, setVim] = useNoteFlag("notesVim");
  const [hardware, setHardware] = useNoteFlag("hardwareKeyboard");
  const { versions, openVersions } = useLocalVersions(n.key, () => setSheet("versions"));
  const [notice, noticeSeen] = useEverythingNotice(place);

  const back = () => nav({ type: "pop" });

  /** Access belongs to an artifact, and a new note is one from its first version on. */
  async function openFirstAccess() {
    const session = n.session.current;
    await session?.keepNow();
    if (!session || n.session.current !== session) return;
    if (session.state.artifactId) setSheet("access");
    else toast(isBlank(session.state.text) ? "Write something first, then choose who can read it." : "Not saved yet. Try again.");
  }

  async function move(sourceId: string, onlyYou: boolean) {
    const key = n.key.current;
    const session = n.session.current;
    if (!key || !session || moving) return;
    // Nobody types into a note while it is on its way.
    setMoving(true);
    const said = await moveNote(key, { place: sourceId, onlyYou }, () => session.flush())
      .then((words) => {
        session.gone();
        return words;
      })
      .finally(() => setMoving(false));
    toast(said);
    // The person may have left the note meanwhile: then no page is replaced.
    if (n.session.current !== session) return;
    setSheet(null);
    nav({ type: "replace", screen: { name: "canvas", source: sourceId, note: key } });
  }

  async function remove() {
    const key = n.key.current;
    const session = n.session.current;
    if (!key || !session) return;
    const store = notes.of(props.at.place);
    // Undo brings back what the file has, so the last letters go there first. A phone that can't write has them in memory.
    if (n.local) await session.flush().catch(() => undefined);
    try {
      const record = await store.get(key);
      if (record) {
        const title = record.text.title.trim() || S.libraryLater.untitledCanvas;
        const deleted = await deleteNote(key, title, { store, open: () => false });
        if (!isBlank(record.text) || record.versions?.length) showDeleted(deleted, toast, () => undefined);
      }
    } catch (e) {
      setSheet(null);
      return toast(errorText(e));
    }
    session.gone();
    setSheet(null);
    back();
  }

  const { blank, status } = headOf(state, props.at);
  useSpokenOnIOS(status);
  const owner = state?.owner;
  const failed = state?.status === "failed";
  const notSaved = failed || state?.status === "tooLong";
  const readOnly = busy || moving || !!state?.old || !!state?.closed;
  return (
    <AboveKeyboard>
      {low ? null : (
        <View style={[styles.nav, { borderBottomColor: colors.line }]}>
          <IconButton icon="back" label="Back" onPress={back} testID="note-back" />
          <NoteStatus status={status} failed={failed} notSaved={notSaved} onRetry={() => n.session.current?.retry()} />
          <IconButton icon="dots" label="More" onPress={() => setSheet("menu")} testID="note-more" />
        </View>
      )}
      {owner ? (
        keyboardUp ? null : (
          <SharedNoteHeading
            owner={owner}
            closed={!!state.closed}
            title={state.text.title.trim() || S.libraryLater.untitledCanvas}
            place={place}
            id={state.artifactId}
          />
        )
      ) : (
        <View testID="note-meta" style={[styles.meta, low && styles.away]}>
          <NotePlace
            place={props.at.place}
            name={place?.name}
            empty={!!state?.loaded && blank}
            disabled={busy || moving}
            onMove={n.local && state?.loaded && !isBlank(state.text) ? () => setSheet("move") : undefined}
          />
          <View style={styles.readers}>
            <Text {...notRead} style={[styles.metaText, { color: colors.muted }]}>
              ·
            </Text>
            <NoteWho
              onAgents={setAgentAccess}
              people={mentions}
              opening={!!props.at.artifactId && !state?.artifactId}
              failed={mentions.failed || notSaved}
              place={place}
              artifactId={state?.artifactId}
              onOpen={() => setSheet("access")}
              startsOnlyYou={n.session.current?.startsOnlyYou}
              onFirst={() => void openFirstAccess()}
            />
          </View>
        </View>
      )}
      <Messages low={low} spare={spare}>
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
              notice && !owner
                ? {
                    onOk: noticeSeen,
                    onOnlyYou: () => {
                      void notePrefs.setStart("owner");
                      noticeSeen();
                      toast("New notes start as Only you. This note stays as it is.");
                    },
                  }
                : undefined
            }
          />
        ) : null}
        <NoteProblem state={state} problem={problem} discard={() => setSheet("delete")} save={() => n.session.current?.saveRefused()} />
        <MentionQuestions compact mentions={mentions} />
      </Messages>
      <NoteLeaving session={n.session} local={n.local} />
      {mentions.person ? <MentionCard key={mentions.person.person?.id} mentions={mentions} /> : null}
      {n.opening !== undefined ? (
        <NoteEditorView
          ref={editor}
          measure={measure}
          text={n.opening}
          bodyOnly={!!owner}
          readOnly={readOnly}
          vim={!!vim && !!hardware}
          names={mentions.lit?.names}
          onMention={mentions.lit?.open}
          pictures={pictures}
          onText={(text) => n.typed(text)}
          onSelection={setHere}
          onHardwareKeyboard={() => setHardware(true)}
          onVimCommand={(c) => (c === "leave" ? back() : void n.session.current?.keep())}
        />
      ) : (
        <NoteWait failed={!!state?.error} onRetry={() => n.session.current?.retry()} />
      )}
      {low ? null : (
        <NoteFiles
          files={n.files}
          attaching={attaching}
          readOnly={readOnly}
          setFiles={n.setFiles}
          oneLine={oneLine}
          failed={!!problem}
          onShow={() => editor.current?.rest()}
        />
      )}
      {low || state?.closed ? null : (
        <NoteToolbar
          {...here}
          disabled={readOnly || n.opening === undefined}
          keyboardUp={keyboardUp}
          onAction={(a) => editor.current?.act(a)}
          onPhoto={place ? () => void attach(() => pickPhotos("camera", sharpChoice(place.client))) : undefined}
          onAttach={place ? () => void attach(async () => readFiles(await pickFiles(), sharpChoice(place.client))) : undefined}
        />
      )}
      <NoteMenuSheet
        visible={sheet === "menu"}
        onClose={() => setSheet(null)}
        onFind={() => editor.current?.act("find")}
        onMove={n.local && state?.loaded ? () => setSheet("move") : undefined}
        onVersions={n.local ? () => void openVersions() : undefined}
        agentAccess={agentAccess}
        onAccess={state?.artifactId && !owner ? () => setSheet("access") : undefined}
        onOpen={
          place && state?.artifactId && !state.closed
            ? () => nav({ type: "open", source: place.id, id: state.artifactId ?? "" })
            : undefined
        }
        onDelete={
          state?.loaded && !moving && (n.local || (state.closed && state.status === "onPhone")) ? () => setSheet("delete") : undefined
        }
        vim={hardware ? { on: !!vim, set: setVim } : undefined}
      />
      <ConfirmSheet
        visible={sheet === "delete"}
        title={state?.closed ? "Delete my text?" : "Delete this note?"}
        message={
          state?.closed
            ? "Only your unsent text on this phone will be deleted. The original note stays as it is."
            : "It is only on this phone. Its history is deleted too."
        }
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
      {place && sheet === "access" ? (
        <AccessSheet artifact={{ kind: "canvas" }} id={state?.artifactId ?? null} onClose={() => setSheet(null)} />
      ) : null}
    </AboveKeyboard>
  );
}

/** What stands in the place of the text until the note is there. */
function NoteWait({ failed, onRetry }: { failed: boolean; onRetry: () => void }) {
  const { colors } = useTheme();
  return (
    <View style={styles.wait}>
      {failed ? (
        <LinkButton label="Try again" onPress={onRetry} testID="note-retry" />
      ) : (
        <Text style={[styles.metaText, { color: colors.muted }]}>Loading…</Text>
      )}
    </View>
  );
}

/** What is said above the text. Where a low page is for the text first, it can be scrolled in the room that is left. */
function Messages({ low, spare, children }: { low: boolean; spare?: number; children: ReactNode }) {
  if (!textFirst()) return children;
  return (
    <ScrollView
      testID="note-messages"
      style={[styles.messages, low && { maxHeight: spare }]}
      scrollEnabled={low}
      keyboardShouldPersistTaps="always"
    >
      {children}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  nav: { flexDirection: "row", alignItems: "center", minHeight: 48, paddingHorizontal: 4, borderBottomWidth: StyleSheet.hairlineWidth },
  status: { flex: 1, minHeight: 44, alignItems: "center", justifyContent: "center" },
  statusText: { fontFamily: MONO, fontSize: 13 },
  readers: { flexDirection: "row", alignItems: "center", gap: 6, maxWidth: "100%" },
  meta: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", gap: 6, paddingHorizontal: 16, minHeight: 32 },
  // Out of sight and not taken down: what it knows about the readers stays.
  away: { display: "none" },
  // As tall as what it says; only a low page limits it.
  messages: { flexGrow: 0, flexShrink: 0 },
  metaText: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  wait: { flex: 1, alignItems: "center", justifyContent: "center" },
});
