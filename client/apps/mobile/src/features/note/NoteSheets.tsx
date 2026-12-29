import { useEffect, useState } from "react";
import { S } from "@cadenza/strings";
import { shortAgo, type DraftText } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { placesOf } from "../../lib/newPlace";
import { moveWords } from "../../lib/notes/move";
import type { LocalVersion } from "../../lib/notes/store";
import { notePrefs } from "../../native/notePrefs";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { signOf } from "../../ui/signOf";
import { SheetItem } from "../../ui/SheetItem";
import { SourcePicker } from "../sources/SourcePicker";

const words = {
  move: "Move to a source",
  moveHint: "Its history stays on this phone.",
  versions: "History on this phone",
  versionsHint: "Saved when you leave the note or stop for five minutes. Keeps the newest 20.",
  putBack: "Restore this text",
  access: S.menu.whoCanRead,
  find: "Find",
  vim: "Vim keys",
  open: "Versions and sharing",
} as const;

/** The note's ⋯ menu. What a note can't do is not listed. */
export function NoteMenuSheet(props: {
  visible: boolean;
  onClose: () => void;
  onFind: () => void;
  onMove?: () => void;
  onVersions?: () => void;
  agentAccess?: string;
  onAccess?: () => void;
  onOpen?: () => void;
  onDelete?: () => void;
  /** Offered only on a phone that has used a keyboard with real keys. */
  vim?: { on: boolean; set: (on: boolean) => void };
}) {
  const run = (f: () => void) => () => {
    props.onClose();
    f();
  };
  return (
    <Sheet visible={props.visible} title="Note" onClose={props.onClose} testID="note-menu">
      <CellGroup>
        <SheetItem icon="search" label={words.find} onPress={run(props.onFind)} testID="note-find" />
        {props.onMove ? <SheetItem icon="upload" label={words.move} onPress={run(props.onMove)} testID="note-move" /> : null}
        {props.onVersions ? <SheetItem icon="clock" label={words.versions} onPress={run(props.onVersions)} testID="note-versions" /> : null}
        {props.onAccess ? (
          <SheetItem
            icon={signOf(props.agentAccess)}
            label={words.access}
            hint={props.agentAccess}
            onPress={run(props.onAccess)}
            testID="note-access"
          />
        ) : null}
        {props.onOpen ? <SheetItem icon="share" label={words.open} onPress={run(props.onOpen)} testID="note-open" /> : null}
        {props.onDelete ? <SheetItem icon="close" label="Delete" onPress={run(props.onDelete)} testID="note-delete" /> : null}
        {props.vim ? (
          <SheetItem
            kind="switch"
            label={words.vim}
            checked={props.vim.on}
            onPress={() => props.vim?.set(!props.vim.on)}
            testID="note-vim"
          />
        ) : null}
      </CellGroup>
    </Sheet>
  );
}

/** Asks which source a phone-only note moves to, and says who will read it there before anything is sent. */
export function MoveNoteSheet(props: {
  visible: boolean;
  onClose: () => void;
  onMove: (sourceId: string, onlyYou: boolean) => Promise<void>;
}) {
  const { sources } = useShell();
  const places = placesOf(sources);
  const [picked, setPicked] = useState<string>();
  const [level, setLevel] = useState<number>();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  // One that was picked and is gone is asked about again: the last one left is not taken in its place.
  const to = picked ? places.find((p) => p.id === picked) : places.length === 1 ? places[0] : undefined;
  const lost = !!picked && !to;
  useEffect(() => {
    if (!props.visible && lost) setPicked(undefined);
  }, [props.visible, lost]);
  // Asked only once the sheet is open: a note of this phone only reaches no source until the person moves it.
  const client = to && props.visible ? sources.conns[to.id]?.client : undefined;
  useEffect(() => {
    let live = true;
    setLevel(undefined);
    void client?.call("access").then(
      (a) => live && setLevel(a.level),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);
  // The way new notes start stands out.
  const [mine, setMine] = useState(true);
  useEffect(() => {
    if (props.visible) void notePrefs.start().then((s) => setMine(s === "owner"));
  }, [props.visible]);
  async function move(onlyYou: boolean) {
    if (!to) return;
    setBusy(true);
    setProblem("");
    try {
      await props.onMove(to.id, onlyYou);
    } catch (e) {
      setProblem(`Not moved. It is still on this phone. ${errorText(e)}`);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Sheet visible={props.visible} title={words.move} onClose={props.onClose} testID="note-move-sheet">
      {places.length ? null : <Note>Sign in to a source first.</Note>}
      <SourcePicker label="Sources" sources={places} value={to?.id} onChange={setPicked} evenOne={!!picked} />
      {lost && places.length ? <Note>Choose a server.</Note> : null}
      {to ? <Note tone="strong">{moveWords(to.name, level)}</Note> : null}
      <Note>{words.moveHint}</Note>
      {problem ? (
        <Note tone="error" testID="note-not-moved">
          {problem}
        </Note>
      ) : null}
      <Button
        title="Move"
        kind={mine ? "secondary" : "primary"}
        disabled={!to || busy}
        busy={busy}
        onPress={() => void move(false)}
        testID="note-move-go"
      />
      <Button
        title="Move as Only you"
        kind={mine ? "primary" : "secondary"}
        disabled={!to || busy}
        onPress={() => void move(true)}
        testID="note-move-only-you"
      />
    </Sheet>
  );
}

/** The earlier texts of a phone-only note, newest first. */
export function LocalVersionsSheet(props: {
  visible: boolean;
  onClose: () => void;
  versions: readonly LocalVersion[];
  now: number;
  onPutBack: (text: DraftText) => void;
}) {
  const [open, setOpen] = useState<number>();
  const list = [...props.versions].reverse();
  return (
    <Sheet visible={props.visible} title={words.versions} onClose={props.onClose} testID="note-versions-sheet">
      <Note>{words.versionsHint}</Note>
      {list.length ? null : <Note>No history yet.</Note>}
      <CellGroup>
        {list.map((v) => (
          <SheetItem
            key={v.at}
            kind="radio"
            label={v.text.title.trim() || v.text.body.trim().split("\n")[0] || "Empty"}
            hint={`${shortAgo(v.at, props.now)} · ${v.text.body.length} characters`}
            checked={open === v.at}
            onPress={() => setOpen(v.at)}
            testID={`note-version-${v.at}`}
          />
        ))}
      </CellGroup>
      <Button
        title={words.putBack}
        kind="primary"
        disabled={open === undefined}
        onPress={() => {
          const v = list.find((x) => x.at === open);
          if (v) props.onPutBack(v.text);
          props.onClose();
        }}
        testID="note-put-back"
      />
    </Sheet>
  );
}
