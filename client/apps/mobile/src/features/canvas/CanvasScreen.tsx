import { useEffect, useRef, useState, type ComponentRef } from "react";
import { Image, Linking, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, View } from "react-native";
import { Text, TextInput } from "../../ui/Text";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import {
  attachFiles,
  draftConflictWords,
  markdownBlocks,
  prefixLine,
  uploadProblem,
  watchReaders,
  wrapSelection,
  type DraftChoice,
  type Edit,
  type MdBlock,
  type ReadersWatch,
  type Span,
  readersLine,
} from "@cadenza/app-state";
import { uploadFiles, type Client, type UploadItem } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { pickFiles, readFiles } from "../../native/files";
import { pickPhotos } from "../../native/photos";
import { MONO, SANS, useTheme } from "../../theme";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Icon } from "../../ui/Icon";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { useCanvasDraft } from "./useCanvasDraft";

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

/** New canvas: Markdown with Write and Preview, and a private draft saved as you type. Publish makes it version 1. */
export function CanvasScreen(props: { artifactId?: string; draftId?: string } = {}) {
  const { colors } = useTheme();
  const { client, sourceId, sync } = useApp();
  const { nav, toast } = useShell();
  const insets = useSafeAreaInsets();
  const d = useCanvasDraft({ artifactId: props.artifactId, draftId: props.draftId }, () =>
    toast("Draft not saved — open the canvas again to retry."),
  );
  // Once it is a new canvas, it is not the one it began as, nor has it that one's readers.
  const editing = !!d.canvas;
  const [mode, setMode] = useState<Mode>("write");
  const [sel, setSel] = useState({ start: 0, end: 0 });
  const [working, setWorking] = useState<"publish" | "choose" | "discard">();
  const busy = !!working;
  const [unsaved, setUnsaved] = useState(false);
  const { attach, attaching } = useCanvasAttachments(client, d);
  const [readers, setReaders] = useState<number>();
  const watch = useRef<ReadersWatch>(undefined);
  const readOf = d.canvas;
  const body = useRef<ComponentRef<typeof TextInput>>(null);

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
    setWorking("publish");
    try {
      const id = await d.publish(() => watch.current?.confirm());
      toast(editing ? "Published a new version" : "Published. Only you can see it until you allow an agent");
      nav({ type: "open", source: sourceId, id });
    } catch {
      // Why is on the screen already.
    } finally {
      setWorking(undefined);
    }
  }

  async function cancel() {
    try {
      await d.flush();
    } catch {
      setUnsaved(true);
      return;
    }
    if (!d.empty) toast("Draft saved");
    nav({ type: "pop" });
  }

  async function choose(choice: DraftChoice) {
    setWorking("choose");
    try {
      await d.choose(choice);
      if (choice === "both") toast(draftConflictWords.kept);
    } catch {
      // The save's error is on the screen already.
    } finally {
      setWorking(undefined);
    }
  }

  async function discard() {
    setWorking("discard");
    const id = await d.discard();
    if (id) nav({ type: "open", source: sourceId, id });
    setWorking(undefined);
  }

  const disabled = d.empty || busy || d.conflict || attaching > 0;
  return (
    <KeyboardAvoidingView style={[styles.fill, { backgroundColor: colors.bg }]} behavior={Platform.OS === "ios" ? "padding" : undefined}>
      <View style={[styles.nav, { borderBottomColor: colors.line }]}>
        <Pressable
          testID="canvas-cancel"
          accessibilityRole="button"
          accessibilityState={{ disabled: working === "discard" }}
          disabled={working === "discard"}
          onPress={() => void cancel()}
          style={styles.txtbtn}
        >
          <Text style={[styles.navText, { color: colors.text }]}>Cancel</Text>
        </Pressable>
        <Text accessibilityRole="header" style={[styles.mid, { color: colors.text }]}>
          {editing ? "Edit canvas" : "New canvas"}
        </Text>
        <Pressable
          testID="canvas-publish"
          accessibilityRole="button"
          accessibilityState={{ disabled }}
          disabled={disabled}
          onPress={() => void publish()}
          style={[styles.txtbtn, { opacity: disabled ? 0.4 : 1 }]}
        >
          <Text style={[styles.navText, styles.strong, { color: colors.accentInk }]}>Publish</Text>
        </Pressable>
      </View>
      {/* Beside the button, which stays in view: a long text puts everything under it off the screen. */}
      {d.stopped ? (
        <View style={styles.stopped}>
          <Note tone="error" testID="canvas-stopped">
            {d.stopped}
          </Note>
        </View>
      ) : null}
      <ScrollView contentContainerStyle={styles.ed} keyboardShouldPersistTaps="handled">
        {d.shown ? (
          <TextInput
            key={`title${d.shown}`}
            testID="canvas-title"
            accessibilityLabel="Title"
            value={d.content.title}
            editable={!busy}
            onChangeText={(title) => d.change({ title })}
            placeholder="Untitled canvas"
            placeholderTextColor={colors.lineStrong}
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
            style={[styles.body, { color: colors.text, backgroundColor: colors.sheet, borderColor: colors.line }]}
          />
        ) : (
          <View testID="canvas-preview" style={[styles.preview, { backgroundColor: colors.sheet, borderColor: colors.line }]}>
            {d.content.body.trim() ? (
              markdownBlocks(d.content.body, d.content.files).map((b, i) => <Block key={i} b={b} />)
            ) : (
              <Text style={[styles.para, { color: colors.muted }]}>Nothing to preview yet.</Text>
            )}
          </View>
        )}
        {d.content.files.length || attaching ? (
          <View style={styles.files}>
            <Text style={[styles.lbl, { color: colors.muted }]}>Attached</Text>
            {d.content.files.map((f) => (
              <View key={f.sha256} style={[styles.file, { backgroundColor: colors.sheet2, borderColor: colors.line }]}>
                <Text numberOfLines={1} style={[styles.fileName, { color: colors.text }]}>
                  {f.name}
                </Text>
                <LinkButton
                  label="Remove"
                  accessibilityLabel={`Remove ${f.name}`}
                  disabled={busy}
                  onPress={() => d.change({ files: d.content.files.filter((x) => x.sha256 !== f.sha256) })}
                />
              </View>
            ))}
            {attaching ? <Text style={[styles.draft, { color: colors.muted }]}>Uploading {attaching}…</Text> : null}
          </View>
        ) : null}
        <Notices d={d} busy={busy} choose={(c) => void choose(c)} />
        {readers !== undefined ? <Text style={[styles.draft, { color: colors.text2 }]}>{readersLine(readers)}</Text> : null}
        <View style={styles.draftRow}>
          <Text style={[styles.draft, { color: colors.muted }]}>
            {editing && d.published
              ? `Published version ${d.published}. Changes are a private draft until you publish.`
              : "Private draft. Agents see it only after you publish."}
          </Text>
          {d.saved && !d.conflict ? (
            <LinkButton label="Discard draft" danger disabled={busy || attaching > 0} onPress={() => void discard()} />
          ) : null}
        </View>
      </ScrollView>
      <View style={[styles.edbar, { backgroundColor: colors.sheet, borderTopColor: colors.line, paddingBottom: 8 + insets.bottom }]}>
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
          onPress={() => void attach(() => pickPhotos("camera"))}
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
          onPress={() => void attach(async () => readFiles(await pickFiles()))}
          style={[styles.tb, styles.attach]}
        >
          <Icon name="clip" size={20} color={colors.text} />
          <Text style={[styles.navText, { color: colors.text }]}>Attach</Text>
        </Pressable>
      </View>
      <ConfirmSheet
        visible={unsaved}
        title="Leave without saving?"
        message="Your last changes are not saved. This phone keeps them until you close the app: open the canvas again to retry."
        confirmLabel="Leave"
        cancelLabel="Keep editing"
        danger
        onConfirm={() => nav({ type: "pop" })}
        onCancel={() => setUnsaved(false)}
      />
    </KeyboardAvoidingView>
  );
}

function useCanvasAttachments(client: Client, d: ReturnType<typeof useCanvasDraft>) {
  const [attaching, setAttaching] = useState(0);
  async function attach(get: () => Promise<UploadItem[]>) {
    d.setError("");
    try {
      const items = await get();
      const bad = items.map((i) => uploadProblem({ name: i.name, type: i.type, size: i.data.size })).find(Boolean);
      const ok = items.filter((i) => !uploadProblem({ name: i.name, type: i.type, size: i.data.size }));
      if (bad) d.setError(bad);
      if (!ok.length) return;
      setAttaching((n) => n + ok.length);
      try {
        const refs = await uploadFiles(client, ok);
        d.change({ files: attachFiles(d.content.files, refs) });
      } finally {
        setAttaching((n) => n - ok.length);
      }
    } catch (e) {
      d.setError(errorText(e));
    }
  }
  return { attach, attaching };
}

/** What the person has to know or choose before the canvas can be saved or published. */
function Notices({ d, busy, choose }: { d: ReturnType<typeof useCanvasDraft>; busy: boolean; choose: (c: DraftChoice) => void }) {
  return (
    <>
      {d.conflict ? (
        <View testID="canvas-conflict">
          <Note tone="strong">{draftConflictWords.what}</Note>
          <View style={styles.choices}>
            {CHOICES.map((c) => (
              <LinkButton key={c} label={draftConflictWords[c]} disabled={busy} onPress={() => choose(c)} />
            ))}
          </View>
        </View>
      ) : null}
      {d.error ? (
        <Note tone="error" testID="canvas-error">
          {d.error}
        </Note>
      ) : null}
    </>
  );
}

function PreviewFile({ block: { file, alt } }: { block: Extract<MdBlock, { kind: "file" }> }) {
  const { files } = useApp();
  const { colors } = useTheme();
  const [uri, setUri] = useState("");
  useEffect(() => {
    let active = true;
    void files.get(file.sha256).then(
      (url) => {
        if (active) setUri(url);
      },
      () => {},
    );
    return () => {
      active = false;
    };
  }, [files, file.sha256]);
  if (!uri) return <Text style={{ color: colors.muted }}>{file.name}</Text>;
  if (file.type.startsWith("image/"))
    return <Image accessibilityLabel={alt} source={{ uri }} resizeMode="contain" style={{ width: "100%", height: 200 }} />;
  return <LinkButton label={file.name} onPress={() => void Linking.openURL(uri)} />;
}

function Spans(props: { spans: Span[] }) {
  return (
    <>
      {props.spans.map((s, i) => (
        <Text
          key={i}
          style={[s.bold && { fontWeight: "700" }, s.italic && { fontStyle: "italic" }, s.code && { fontFamily: MONO, fontSize: 14 }]}
        >
          {s.text}
        </Text>
      ))}
    </>
  );
}

/** One block of the Preview, from @cadenza/app-state's small Markdown reader. */
function Block(props: { b: MdBlock }) {
  const { colors } = useTheme();
  const b = props.b;
  const c = { color: colors.text };
  switch (b.kind) {
    case "file":
      return <PreviewFile key={b.file.sha256} block={b} />;
    case "heading":
      return (
        <Text accessibilityRole="header" style={[styles.h, c, { fontSize: b.level === 1 ? 24 : b.level === 2 ? 20 : 17 }]}>
          <Spans spans={b.spans} />
        </Text>
      );
    case "list":
      return (
        <View style={styles.list}>
          {b.items.map((it, i) => (
            <Text key={i} style={[styles.para, c]}>
              {b.ordered ? `${i + 1}. ` : "• "}
              <Spans spans={it} />
            </Text>
          ))}
        </View>
      );
    case "table":
      return (
        <View style={[styles.table, { borderColor: colors.lineStrong }]}>
          {[b.head, ...b.rows].map((row, r) => (
            <View key={r} style={[styles.tableRow, r === 0 && { backgroundColor: colors.sheet2 }]}>
              {row.map((cell, k) => (
                <Text key={k} style={[styles.tableCell, c, { borderColor: colors.lineStrong }, r === 0 && styles.tableHead]}>
                  <Spans spans={cell} />
                </Text>
              ))}
            </View>
          ))}
        </View>
      );
    case "quote":
      return (
        <Text style={[styles.para, styles.quote, { color: colors.text2, borderLeftColor: colors.lineStrong }]}>
          <Spans spans={b.spans} />
        </Text>
      );
    case "code":
      return <Text style={[styles.code, c, { backgroundColor: colors.sheet2 }]}>{b.text}</Text>;
    case "paragraph":
      return (
        <Text style={[styles.para, c]}>
          <Spans spans={b.spans} />
        </Text>
      );
  }
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  nav: { flexDirection: "row", alignItems: "center", minHeight: 48, paddingHorizontal: 8, borderBottomWidth: StyleSheet.hairlineWidth },
  txtbtn: { height: 44, justifyContent: "center", paddingHorizontal: 10 },
  navText: { fontFamily: MONO, fontSize: 16 },
  strong: { fontWeight: "700" },
  stopped: { paddingHorizontal: 12, paddingBottom: 8 },
  mid: { flex: 1, textAlign: "center", fontFamily: MONO, fontSize: 16, fontWeight: "600" },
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
  preview: { minHeight: 240, borderRadius: 14, borderWidth: 1, paddingVertical: 14, paddingHorizontal: 16, gap: 10 },
  h: { fontFamily: SANS, fontWeight: "700" },
  para: { fontFamily: SANS, fontSize: 16, lineHeight: 26 },
  list: { gap: 4 },
  quote: { borderLeftWidth: 2, paddingLeft: 10 },
  table: { borderTopWidth: 1, borderLeftWidth: 1 },
  tableRow: { flexDirection: "row" },
  tableCell: { flex: 1, fontFamily: SANS, fontSize: 15, lineHeight: 22, padding: 6, borderRightWidth: 1, borderBottomWidth: 1 },
  tableHead: { fontWeight: "600" },
  code: { fontFamily: MONO, fontSize: 14, lineHeight: 20, padding: 10, borderRadius: 8 },
  files: { gap: 8 },
  lbl: { fontFamily: MONO, fontSize: 13, fontWeight: "600", marginTop: 4 },
  file: {
    flexDirection: "row",
    alignItems: "center",
    gap: 8,
    borderWidth: 1,
    borderRadius: 12,
    paddingLeft: 12,
    paddingRight: 4,
    minHeight: 48,
  },
  fileName: { flex: 1, fontFamily: MONO, fontSize: 14, fontWeight: "600" },
  choices: { flexDirection: "row", flexWrap: "wrap", columnGap: 20, paddingHorizontal: 2 },
  draftRow: { flexDirection: "row", alignItems: "center", flexWrap: "wrap", gap: 8 },
  draft: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  edbar: {
    flexDirection: "row",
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
