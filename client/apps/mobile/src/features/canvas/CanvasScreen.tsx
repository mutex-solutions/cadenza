import { useEffect, useRef, useState, type ComponentRef } from "react";
import { Pressable, ScrollView, StyleSheet, useWindowDimensions, View } from "react-native";
import { useSpokenOnIOS } from "../../ui/spoken";
import { Text, TextInput } from "../../ui/Text";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import {
  attachFiles,
  draftConflictWords,
  showDeleted,
  unsavedWords,
  prefixLine,
  sharpChoice,
  uploadProblem,
  watchReaders,
  wrapSelection,
  type DraftChoice,
  type Edit,
  type ReadersWatch,
  notAdded,
  roomFor,
  readersLine,
  uploadTo,
} from "@cadenza/app-state";
import type { UploadItem } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { pickFiles, readFiles } from "../../native/files";
import { pickPhotos } from "../../native/photos";
import { MONO, SANS, useTheme } from "../../theme";
import { AboveKeyboard } from "../../ui/AboveKeyboard";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Icon } from "../../ui/Icon";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { useTextScale } from "../../ui/useLargeText";
import { useKeyboardCover } from "../../ui/useKeyboardHeight";
import { CanvasPlace } from "./CanvasPlace";
import { CanvasPreview } from "./CanvasPreview";
import { canvasesSaved, canvasSaved } from "./unsavedCanvases";
import { useCanvasDraft } from "./useCanvasDraft";
import { useCaretInView } from "./useCaretInView";

type Mode = "write" | "preview";
const MODES = [
  { value: "write", label: "Write" },
  { value: "preview", label: "Preview" },
] as const;

const CHOICES: DraftChoice[] = ["both", "mine", "theirs"];

/** The toolbar's Markdown buttons: what each puts around the selection or at the line's start. */
const TOOLS: { label: string; mark: string; edit: (e: Edit) => Edit }[] = [
  { label: "Heading", mark: "H", edit: (e) => prefixLine(e, "## ") },
  { label: "Bold", mark: "B", edit: (e) => wrapSelection(e, "**", "**", "bold") },
  { label: "Italic", mark: "I", edit: (e) => wrapSelection(e, "_", "_", "italic") },
  { label: "List", mark: "•", edit: (e) => prefixLine(e, "- ") },
  { label: "Quote", mark: "❝", edit: (e) => prefixLine(e, "> ") },
  { label: "Code", mark: "</>", edit: (e) => wrapSelection(e, "`", "`", "code") },
];

/** What leaving means for changes the source doesn't have. */
const UNSAVED = {
  kept: "Your last changes are not saved yet. This phone keeps them until they are, or until you sign out.",
  lost: "Your last changes are not saved, and this phone can't keep them. Copy them before you leave.",
};

const whereUnsaved = (source: string): Promise<keyof typeof UNSAVED> =>
  canvasesSaved(source).then(
    () => "kept",
    () => "lost",
  );

/** New note: Markdown with Write and Preview, and a private draft saved as you type. Publish makes it version 1. */
export function CanvasScreen(props: { artifactId?: string; draftId?: string } = {}) {
  const { colors } = useTheme();
  const { client, sourceId, sync } = useApp();
  const { sources, nav, toast } = useShell();
  const insets = useSafeAreaInsets();
  const keyboard = useKeyboardCover() > 0;
  const d = useCanvasDraft(
    { artifactId: props.artifactId, draftId: props.draftId },
    { onKept: (e) => toast(unsavedWords.later(e)), onShown: toast },
  );
  // Once it is a new canvas, it is not the one it began as, nor has it that one's readers.
  const editing = !!d.canvas;
  const [mode, setMode] = useState<Mode>("write");
  const [sel, setSel] = useState({ start: 0, end: 0 });
  const [busy, setBusy] = useState(false);
  const [unsaved, setUnsaved] = useState<keyof typeof UNSAVED>();
  const { attach, attaching, left } = useCanvasAttachments(d);
  const [readers, setReaders] = useState<number>();
  const watch = useRef<ReadersWatch>(undefined);
  const readOf = d.canvas;
  const body = useRef<ComponentRef<typeof TextInput>>(null);
  const caret = useCaretInView(sel.end >= d.content.body.length);

  useEffect(() => {
    const w = watchReaders({ client, onChange: sync.onChange, artifactId: readOf }, setReaders);
    watch.current = w;
    return w.stop;
  }, [client, sync, readOf]);

  function tool(edit: (e: Edit) => Edit) {
    const out = edit({ text: d.content.body, start: sel.start, end: sel.end });
    d.change({ body: out.text });
    setSel({ start: out.start, end: out.end });
    body.current?.focus();
  }

  async function publish() {
    setBusy(true);
    try {
      const id = await d.publish(() => watch.current?.confirm());
      toast(editing ? "Published a new version" : "Published");
      sources.library.returned(sourceId, id);
      nav({ type: "open", source: sourceId, id });
    } catch {
      // Why is on the screen already.
    } finally {
      setBusy(false);
    }
  }

  async function cancel() {
    if (d.leaveDuringDiscard()) {
      nav({ type: "pop" });
      return;
    }
    try {
      await d.flush();
    } catch {
      setUnsaved(await whereUnsaved(sourceId));
      return;
    }
    if (!d.empty) toast("Draft saved");
    nav({ type: "pop" });
  }

  async function choose(choice: DraftChoice) {
    setBusy(true);
    try {
      await d.choose(choice);
      if (choice === "both") toast(draftConflictWords.kept);
    } catch {
      // The error is on the screen already.
    } finally {
      setBusy(false);
    }
  }

  async function discard() {
    setBusy(true);
    const id = await d.discard((gone) => showDeleted(gone, toast, canvasSaved));
    if (id) nav({ type: "open", source: sourceId, id });
    setBusy(false);
  }

  const disabled = d.empty || busy || !!d.question || attaching > 0;
  return (
    <AboveKeyboard>
      <CanvasBar editing={editing} disabled={disabled} cancel={() => void cancel()} publish={() => void publish()} />
      {/* Beside the button, which stays in view: a long text puts everything under it off the screen. */}
      {d.stopped ? (
        <View style={styles.stopped}>
          <Note tone="error" testID="canvas-stopped">
            {d.stopped}
          </Note>
        </View>
      ) : null}
      {d.question ? <Question text={d.question} busy={busy} choose={(c) => void choose(c)} /> : null}
      <ScrollView {...caret.scroller} testID="canvas-scroll" contentContainerStyle={styles.ed} keyboardShouldPersistTaps="handled">
        <CanvasPlace move={d.move} published={editing} disabled={!d.shown || busy || !!d.question || attaching > 0} onMoving={setBusy} />
        {d.shown ? (
          <TextInput
            key={`title${d.shown}`}
            testID="canvas-title"
            accessibilityLabel="Title"
            value={d.content.title}
            editable={!busy}
            onChangeText={(title) => d.change({ title })}
            placeholder="Untitled note"
            placeholderTextColor={colors.muted}
            style={[styles.title, { color: colors.text }]}
          />
        ) : d.error ? null : (
          <Text style={[styles.para, { color: colors.muted }]}>Loading…</Text>
        )}
        <Segmented<Mode> label="Write or preview" options={MODES} value={mode} onChange={setMode} testID="canvas-mode" />
        {/* A box that is on screen before its text can refuse the text when it comes, and typing would then replace the draft. */}
        {!d.shown ? null : mode === "write" ? (
          <TextInput
            key={`text${d.shown}`}
            ref={body}
            {...caret.box}
            testID="canvas-body"
            accessibilityLabel="Text"
            multiline
            value={d.content.body}
            editable={!busy}
            selection={sel}
            onSelectionChange={(e) => setSel(e.nativeEvent.selection)}
            onChangeText={(text) => d.change({ body: text })}
            placeholder="Write in Markdown. Use the bar below for headings, lists and files."
            placeholderTextColor={colors.muted}
            textAlignVertical="top"
            style={[styles.body, { color: colors.text, backgroundColor: colors.sheet, borderColor: colors.edge }]}
          />
        ) : (
          <CanvasPreview content={d.content} />
        )}
        {d.content.files.length || attaching ? (
          <View style={styles.files}>
            <Text style={[styles.lbl, { color: colors.muted }]}>Attached</Text>
            {d.content.files.map((f) => (
              <View key={`${f.sha256} ${f.name}`} style={[styles.file, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
                <Text numberOfLines={1} style={[styles.fileName, { color: colors.text }]}>
                  {f.name}
                </Text>
                <LinkButton
                  label="Remove"
                  accessibilityLabel={`Remove ${f.name}`}
                  disabled={busy}
                  onPress={() => d.change({ files: d.content.files.filter((x) => x !== f) })}
                />
              </View>
            ))}
            {attaching ? <Text style={[styles.draft, { color: colors.muted }]}>Uploading {attaching}…</Text> : null}
          </View>
        ) : null}
        {left ? (
          <Note tone="error" testID="canvas-left-out">
            {left}
          </Note>
        ) : null}
        {d.error ? (
          <Note tone="error" testID="canvas-error">
            {d.error}
          </Note>
        ) : null}
        {readers !== undefined ? <Text style={[styles.draft, { color: colors.text2 }]}>{readersLine(readers)}</Text> : null}
        <View style={styles.draftRow}>
          <Text style={[styles.draft, { color: colors.muted }]}>
            {editing && d.published
              ? `Published version ${d.published}. Changes are a private draft until you publish.`
              : "Private draft. Agents see it only after you publish."}
          </Text>
          {d.saved && !d.question ? (
            <LinkButton label="Discard draft" danger disabled={busy || attaching > 0} onPress={() => void discard()} />
          ) : null}
        </View>
      </ScrollView>
      <View
        style={[
          styles.edbar,
          { backgroundColor: colors.sheet, borderTopColor: colors.line, paddingBottom: keyboard ? 8 : 8 + insets.bottom },
        ]}
      >
        {TOOLS.map((t) => (
          <Pressable
            key={t.label}
            accessibilityRole="button"
            accessibilityLabel={t.label}
            disabled={busy || mode !== "write"}
            accessibilityState={{ disabled: busy || mode !== "write" }}
            onPress={() => tool(t.edit)}
            style={({ pressed }) => [styles.tb, pressed && { backgroundColor: colors.surface }]}
          >
            <Text style={[styles.tbText, { color: mode === "write" ? colors.text : colors.muted }]}>{t.mark}</Text>
          </Pressable>
        ))}
        <View style={styles.fill} />
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Take a photo"
          accessibilityState={{ disabled: busy }}
          disabled={busy}
          onPress={() => void attach(() => pickPhotos("camera", sharpChoice(client)))}
          style={styles.tb}
        >
          <Icon name="camera" size={20} color={colors.text} />
        </Pressable>
        <Pressable
          testID="canvas-attach"
          accessibilityRole="button"
          accessibilityLabel="Attach files"
          accessibilityState={{ disabled: busy }}
          disabled={busy}
          onPress={() => void attach(async () => readFiles(await pickFiles(), sharpChoice(client)))}
          style={[styles.tb, styles.attach]}
        >
          <Icon name="clip" size={20} color={colors.text} />
          <Text style={[styles.navText, { color: colors.text }]}>Attach</Text>
        </Pressable>
      </View>
      <ConfirmSheet
        visible={!!unsaved}
        title="Leave without saving?"
        message={UNSAVED[unsaved ?? "kept"]}
        confirmLabel="Leave"
        cancelLabel="Keep editing"
        danger
        onConfirm={() => nav({ type: "pop" })}
        onCancel={() => setUnsaved(undefined)}
      />
    </AboveKeyboard>
  );
}

function CanvasBar({
  editing,
  disabled,
  cancel,
  publish,
}: {
  editing: boolean;
  disabled: boolean;
  cancel: () => void;
  publish: () => void;
}) {
  const { colors } = useTheme();
  const [width, setWidth] = useState(useWindowDimensions().width);
  const title = editing ? "Edit note" : "New note";
  // Allow ten points per letter at normal size, plus the bar and button padding.
  const crowded = width < 56 + 10 * useTextScale() * ("Cancel" + title + "Publish").length;
  const heading = (
    <Text accessibilityRole="header" style={[styles.mid, crowded ? styles.ownLine : styles.fill, { color: colors.text }]}>
      {title}
    </Text>
  );
  return (
    <View
      onLayout={(e) => setWidth(e.nativeEvent.layout.width)}
      style={[styles.nav, crowded && styles.wrap, { borderBottomColor: colors.line }]}
    >
      {crowded && heading}
      <Pressable testID="canvas-cancel" accessibilityRole="button" onPress={cancel} style={styles.txtbtn}>
        <Text style={[styles.navText, { color: colors.text }]}>Cancel</Text>
      </Pressable>
      {!crowded && heading}
      <Pressable
        testID="canvas-publish"
        accessibilityRole="button"
        accessibilityState={{ disabled }}
        disabled={disabled}
        onPress={publish}
        style={[styles.txtbtn, { opacity: disabled ? 0.4 : 1 }]}
      >
        <Text style={[styles.navText, styles.strong, { color: colors.accentInk }]}>Publish</Text>
      </Pressable>
    </View>
  );
}

function useCanvasAttachments(d: ReturnType<typeof useCanvasDraft>) {
  const { client, sync } = useApp();
  const [attaching, setAttaching] = useState(0);
  /** Why some were left out. Apart from d.error, which ends with the save of the others. */
  const [left, setLeft] = useState("");
  async function attach(get: () => Promise<UploadItem[]>) {
    d.setError("");
    setLeft("");
    try {
      const items = await get();
      const bad = items.map((i) => uploadProblem({ name: i.name, type: i.type, size: i.data.size })).find(Boolean);
      const good = items.filter((i) => !uploadProblem({ name: i.name, type: i.type, size: i.data.size }));
      const { fit: ok, over } = roomFor(d.content.files.length, good);
      setLeft([bad, over].filter(Boolean).join(" "));
      if (!ok.length) return;
      setAttaching((n) => n + ok.length);
      try {
        const refs = await uploadTo(client, ok);
        d.change({ files: attachFiles(d.content.files, refs) });
      } catch (e) {
        throw notAdded(e, ok, sync.getState().connection === "offline");
      } finally {
        setAttaching((n) => n - ok.length);
      }
    } catch (e) {
      d.setError(errorText(e));
    }
  }
  return { attach, attaching, left };
}

/** What the person has to choose before the canvas can be published. */
function Question({ text, busy, choose }: { text: string; busy: boolean; choose: (c: DraftChoice) => void }) {
  useSpokenOnIOS(text);
  return (
    <View testID="canvas-conflict" accessibilityLiveRegion="polite" style={styles.stopped}>
      <Note tone="strong">{text}</Note>
      <View style={styles.choices}>
        {CHOICES.map((c) => (
          <LinkButton key={c} label={draftConflictWords[c]} disabled={busy} onPress={() => choose(c)} />
        ))}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  wrap: { flexWrap: "wrap", justifyContent: "space-between" },
  nav: {
    flexDirection: "row",
    alignItems: "center",
    minHeight: 48,
    paddingHorizontal: 8,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  txtbtn: { height: 44, justifyContent: "center", paddingHorizontal: 10 },
  navText: { fontFamily: MONO, fontSize: 16 },
  strong: { fontWeight: "700" },
  stopped: { paddingHorizontal: 12, paddingBottom: 8 },
  ownLine: { width: "100%" },
  mid: { textAlign: "center", fontFamily: MONO, fontSize: 16, fontWeight: "600" },
  ed: { paddingTop: 8, paddingHorizontal: 16, paddingBottom: 96, gap: 14 },
  title: { fontFamily: MONO, fontSize: 28, lineHeight: 34, fontWeight: "700", letterSpacing: -0.56, paddingVertical: 4 },
  body: {
    minHeight: 240,
    borderRadius: 14,
    borderWidth: 1,
    paddingVertical: 14,
    paddingHorizontal: 16,
    fontFamily: SANS,
    fontSize: 16,
    lineHeight: 26,
  },
  para: { fontFamily: SANS, fontSize: 16, lineHeight: 26 },
  files: { gap: 8 },
  lbl: { fontFamily: MONO, fontSize: 13, fontWeight: "600", marginTop: 4 },
  file: {
    flexDirection: "row",
    alignItems: "center",
    gap: 8,
    borderWidth: 1,
    borderRadius: 12,
    paddingHorizontal: 12,
    minHeight: 48,
  },
  fileName: { flex: 1, fontFamily: MONO, fontSize: 14, fontWeight: "600" },
  choices: { flexDirection: "row", flexWrap: "wrap", columnGap: 20, paddingHorizontal: 2 },
  draftRow: { flexDirection: "row", alignItems: "center", flexWrap: "wrap", gap: 8 },
  draft: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  edbar: {
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    paddingTop: 8,
    paddingHorizontal: 4,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  tb: { flexShrink: 1, minWidth: 30, height: 40, paddingHorizontal: 2, alignItems: "center", justifyContent: "center", borderRadius: 10 },
  tbText: { fontFamily: MONO, fontSize: 15, fontWeight: "700" },
  attach: { flexDirection: "row", gap: 3, paddingHorizontal: 6, flexShrink: 0 },
});
