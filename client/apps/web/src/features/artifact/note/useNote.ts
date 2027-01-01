// The note page's link between the editor, which loads late, and the saving (NoteSession): starts both, hears the
// server's changes, and saves on every way out of the page.
import { useCallback, useEffect, useRef, useState, type RefObject } from "react";
import { S } from "@cadenza/strings";
import { drawingPicture, isDrawingFile, noteName, retryDelay, roomFor, type NoteOwner } from "@cadenza/app-state";
import { ApiError, PlainError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import type { NoteEditor, NoteSelection, PictureSource, VimMode } from "@cadenza/note-editor";
import { draftsChanged } from "../../../app/drafts.ts";
import { useServices, type Services } from "../../../app/services.tsx";
import { loadEditor } from "./loadEditor.ts";
import { notesStartPref, notesVimPref } from "../../../app/notePrefs.ts";
import { newNoteHere } from "./newNoteHere.ts";
import { NoteSession } from "./noteSession.ts";
import { isLocked, type NotePaper, type NoteView } from "./noteView.ts";
import { startNote, type NoteStart } from "./noteStart.ts";

/** The server's news that may change an open note. */
const NEWS = new Set([
  "draft.changed",
  "post.added",
  "artifact.published",
  "thread.created",
  "artifact.deleted",
  "artifact.restored",
  "shared.changed",
]);

export interface Note {
  phase: "loading" | "load-error" | "ready";
  error: unknown;
  view: NoteView | undefined;
  /** What it is called, as of the last change it told of: your own by its first line with words. */
  title: string;
  /** Whose note it is, when it is somebody else's. */
  owner?: NoteOwner;
  /** The element the editor fills. */
  host: RefObject<HTMLDivElement | null>;
  editor: NoteEditor | undefined;
  session: NoteSession | undefined;
  /** Whether nothing can be written at this moment. */
  locked: () => boolean;
  vimMode: VimMode;
  canUndo: boolean;
  canRedo: boolean;
  task: NoteSelection["task"];
  reload: () => void;
  /** Throws when the note has no room for it. */
  addBlock: (file: FileRef, label: string) => void;
  /**
   * Uploads pictures and puts them at the caret, unless they are not wanted any more by then: that throws. So does a
   * picture there is no room for, once the others are in.
   */
  addPictures: (files: File[], wanted?: () => boolean) => Promise<void>;
}

/** A name no other attached file has: "photo.png", then "photo-2.png". */
function freeName(name: string, taken: Set<string>): string {
  if (!taken.has(name)) return name;
  const dot = name.lastIndexOf(".");
  const [stem, ext] = dot > 0 ? [name.slice(0, dot), name.slice(dot)] : [name, ""];
  for (let n = 2; ; n++) if (!taken.has(`${stem}-${n}${ext}`)) return `${stem}-${n}${ext}`;
}

/**
 * Follows the pictures' addresses as files come and go: the editor draws a picture only from here. The server gives a
 * file only once the text that has it is saved, so what it refused is asked for again then. of: somebody else's note,
 * whose files open through it; one that was only just added is still among your own.
 */
function usePictures(
  files: FileRef[] | undefined,
  editor: NoteEditor | undefined,
  urls: Sources,
  saved: boolean,
  of: string | undefined,
): void {
  const { resolveFile } = useServices();
  useEffect(() => {
    let live = true;
    if (!files) return;
    // A block and its pictures come from the note as any other picture does.
    const link = (sha256: string, name?: string) => {
      const own = () => resolveFile(sha256, name);
      return of ? resolveFile(sha256, name, of).catch(own) : own();
    };
    for (const f of files) {
      const drawing = isDrawingFile(f);
      const target = drawingPicture(files, f) ?? f;
      const key = `${target.sha256} ${f.name}`;
      if (urls.has(key)) continue;
      if (f.block) {
        const draw = (box: HTMLElement) => {
          let closed = false;
          let destroy = () => undefined as void;
          void import("@cadenza/viewer")
            .then(({ renderPost }) => {
              if (closed) return;
              const viewer = renderPost(box, [{ index: 0, file: f }], { resolveFile: link, pageFrame: "/page-frame.html" });
              destroy = () => viewer.destroy();
            })
            .catch(() => {
              if (!closed) box.textContent = f.name;
            });
          return () => {
            closed = true;
            destroy();
          };
        };
        urls.set(key, draw);
        urls.set(f.name, draw);
        editor?.refreshPictures();
        continue;
      }
      const resolve = () => link(target.sha256, target.name);
      const picture = drawing && target === f ? import("../drawing/inline.ts").then((m) => m.renderInline(f, resolve)) : resolve();
      void picture.then(
        (url) => {
          if (!live) return;
          urls.set(key, url);
          urls.set(f.name, url);
          if (drawing) urls.set(`cadenza-file:${f.sha256}`, url);
          editor?.refreshPictures();
        },
        () => undefined,
      );
    }
    return () => {
      live = false;
    };
  }, [files, editor, urls, resolveFile, saved, of]);
}

/** No connection, or a proxy answering for a server that is starting. */
const isAway = (e: unknown) => e instanceof ApiError && (e.offline || [502, 503, 504].includes(e.status));

interface Live {
  editor: NoteEditor;
  session: NoteSession;
  locked: () => boolean;
}

type Sources = Map<string, PictureSource>;
interface PageParts {
  scope: string;
  host: HTMLElement;
  start: NoteStart;
  mod: typeof import("@cadenza/note-editor");
  urls: Sources;
  show: (view: NoteView, title: string) => void;
  onHistory: (canUndo: boolean, canRedo: boolean) => void;
  onSelection: (s: NoteSelection) => void;
  onVimMode: (mode: VimMode) => void;
  leave: () => void;
}

/**
 * The editor as saving needs it. kept is the title of somebody else's note, which stands over the text and not in it.
 * Once `end` was called the editor may go: saving goes on with the text it had.
 */
function paperOf(editor: NoteEditor, mod: PageParts["mod"], kept?: string): NotePaper & { title: () => string; end: () => void } {
  let last: { title: string; body: string } | undefined;
  let title = kept;
  const split = (raw: string) => (title === undefined ? mod.splitNote(raw) : { title, body: raw });
  const text = () => last ?? split(editor.text());
  return {
    text,
    title: () => title ?? noteName(last ? [last.title, ...last.body.split("\n")] : editor.lines()),
    apply: async (next, from) => {
      // The very text of the editor: a title without a line after it is not the same as one with an empty line.
      const raw = last ? "" : editor.text();
      const now = text();
      if (now.title !== from.title || now.body !== from.body) return false;
      if (!last) {
        if (title === undefined) return editor.applyVersion(mod.joinNote(next.title, next.body), raw);
        if (next.body !== now.body && !(await editor.applyVersion(next.body, raw))) return false;
        title = next.title;
        return true;
      }
      // The page is gone, and what it had is still saved from here: the other side's lines go in all the same.
      last = { title: next.title, body: next.body };
      return true;
    },
    setReadOnly: (ro) => editor.setReadOnly(ro),
    end: () => void (last = text()),
  };
}

/** Makes the editor and the saving behind it. */
function makePage(p: PageParts): Live & { stop: () => void } {
  const { mod, start, urls } = p;
  // The editor is made first and tells the session of every change.
  const theirs = !!start.hold.owner;
  const late: { session?: NoteSession } = {};
  let task: NoteSelection["task"] = null;
  const editor = mod.createNoteEditor({
    parent: p.host,
    text: theirs ? start.text.body : mod.joinNote(start.text.title, start.text.body),
    titleLine: !theirs,
    vim: notesVimPref.get(),
    pictureUrl: (name) => urls.get(name) ?? null,
    onHistory: p.onHistory,
    onChange: (c) => {
      if (!c.fromVersion) late.session?.changed();
    },
    onSelection: (selection) => {
      if (selection.task === task) return;
      task = selection.task;
      p.onSelection(selection);
    },
    onVimMode: p.onVimMode,
    onVimCommand: (c) => (c === "save" ? void late.session?.leave() : p.leave()),
  });
  // Under the title when there is text: the first words typed would else change the title.
  if (!theirs && start.text.body.trim()) editor.select(start.text.title.length + 1);
  const paper = paperOf(editor, mod, theirs ? start.text.title : undefined);
  // Saving hears every edit, but a body edit alone changes nothing outside the editor.
  let shown: { title: string; view: NoteView } | undefined;
  const show = (view: NoteView) => {
    const title = paper.title();
    const last = shown;
    if (last && last.title === title && (Object.keys(view) as (keyof NoteView)[]).every((key) => view[key] === last.view[key])) return;
    shown = { title, view };
    p.show(view, title);
  };
  const session = new NoteSession({ scope: p.scope, paper, show, onSaved: draftsChanged }, start);
  late.session = session;
  const stop = () => {
    paper.end();
    session.seen();
    void session.leave();
    session.close();
    editor.destroy();
  };
  return { editor, session, locked: () => !!shown && isLocked(shown.view), stop };
}

/**
 * Hears the server's changes from before the note is read: what comes while the page still loads may not be in what it
 * read, so the note is looked at again once it is there. Gives the start of hearing for a session, and the end.
 */
function listen(onChange: Services["onChange"]): { to: (session: NoteSession) => void; stop: () => void } {
  let session: NoteSession | undefined;
  let missed = false;
  const stop = onChange((e) => {
    // No event: the app was away and caught up, so anything may have changed.
    if (e && !NEWS.has(e.kind)) return;
    if (!session) missed = true;
    else if (!e || session.hold.isAbout(e)) session.heard(!e || e.kind === "shared.changed");
  });
  const to = (s: NoteSession) => {
    session = s;
    if (missed) s.heard(true);
  };
  return { to, stop };
}

/** Saves on every way out of the page and when the network is back. */
function useWaysOut(session: NoteSession | undefined): void {
  useEffect(() => {
    if (!session) return undefined;
    const back = () => void session.flush(true).catch(() => undefined);
    const going = () => void session.leave("hide");
    const hidden = () => {
      if (document.visibilityState !== "hidden") return back();
      // What came since is not seen until the page is back.
      session.seen();
      going();
    };
    document.addEventListener("visibilitychange", hidden);
    window.addEventListener("pagehide", going);
    window.addEventListener("online", back);
    return () => {
      document.removeEventListener("visibilitychange", hidden);
      window.removeEventListener("pagehide", going);
      window.removeEventListener("online", back);
    };
  }, [session]);
}

/** A drawing comes with its picture. */
const filesOf = (file: { name: string; type: string }) => (isDrawingFile(file) ? 2 : 1);
const roomIn = <T extends { name: string; type: string }>(session: NoteSession, files: readonly T[]) =>
  roomFor(session.current().files.length, files, filesOf);

/** Uploads pictures, attaches them under names of their own, and puts them at the caret. Says which had no room left. */
async function putPictures(
  { editor, session }: Live,
  urls: Sources,
  picked: File[],
  upload: Services["upload"],
  wanted = () => true,
): Promise<string> {
  const previews: FileRef[] = [];
  const shown = new Map<FileRef, HTMLImageElement>();
  const refs: FileRef[] = [];
  if (picked.some(isDrawingFile)) {
    const { importInline } = await import("../drawing/inline.ts");
    for (const source of picked) {
      if (!isDrawingFile(source)) refs.push(...(await upload([source])));
      else {
        const drawing = await importInline(source, upload);
        refs.push(drawing.file);
        previews.push(drawing.preview);
        shown.set(drawing.file, drawing.shown);
      }
    }
  } else refs.push(...(await upload(picked)));
  if (!wanted()) throw new PlainError(S.drawing.lost);
  return attach(refs, session, editor, undefined, previews, (ref, name) => {
    const url = shown.get(ref)?.src;
    if (!url) return;
    // Under the names usePictures looks for, which then asks for no other.
    const { sha256 } = drawingPicture(previews, ref) ?? ref;
    for (const key of [`${sha256} ${name}`, name, `cadenza-file:${ref.sha256}`]) urls.set(key, url);
  });
}

/** Says which files had no room left; "" when all went in. */
function attach(
  added: FileRef[],
  session: NoteSession,
  editor: NoteEditor,
  description?: string,
  previews: FileRef[] = [],
  /** Hears what each is called here, before it is in the text. */
  named: (ref: FileRef, name: string) => void = () => undefined,
): string {
  // Asked for now: another picture may have come in while this one went up.
  const { fit: refs, over } = roomIn(session, added);
  if (!refs.length) return over;
  const files = [...session.attached()];
  const taken = new Set(files.map((f) => f.name));
  const inserts = refs.map((ref) => {
    const name = freeName(ref.name, taken);
    taken.add(name);
    named(ref, name);
    return { ...ref, name };
  });
  files.push(...inserts);
  for (const ref of refs) {
    const preview = drawingPicture(previews, ref);
    if (!preview) continue;
    if (!taken.has(preview.name)) files.push(preview);
    taken.add(preview.name);
  }
  session.setFiles(files);
  for (const file of inserts) editor.insertPicture(file.name, isDrawingFile(file) ? S.drawing.name : description);
  return over;
}

/** A server that is away is asked again by itself, after pauses that grow; what it refused waits for Try again. */
function useAskAgain(phase: Note["phase"], error: unknown, setAttempt: (f: (n: number) => number) => void): void {
  const tries = useRef(0);
  useEffect(() => {
    if (phase === "ready") tries.current = 0;
    if (phase !== "load-error" || !isAway(error)) return;
    const timer = setTimeout(() => setAttempt((n) => n + 1), retryDelay(tries.current++));
    return () => clearTimeout(timer);
  }, [phase, error, setAttempt]);
}

/** What the editor says for the page's buttons, and how it says it. */
function useEditorSays(): [
  Pick<Note, "vimMode" | "canUndo" | "canRedo" | "task">,
  Pick<PageParts, "onHistory" | "onSelection" | "onVimMode">,
] {
  const [vimMode, onVimMode] = useState<VimMode>("off");
  const [canUndo, setCanUndo] = useState(false);
  const [canRedo, setCanRedo] = useState(false);
  const [task, setTask] = useState<NoteSelection["task"]>(null);
  const [tell] = useState(() => ({
    onHistory: (undo: boolean, redo: boolean) => {
      setCanUndo(undo);
      setCanRedo(redo);
    },
    onSelection: (s: NoteSelection) => setTask(s.task),
    onVimMode,
  }));
  return [{ vimMode, canUndo, canRedo, task }, tell];
}

function useLoading() {
  const [phase, setPhase] = useState<Note["phase"]>("loading");
  const [error, setError] = useState<unknown>(null);
  const [attempt, setAttempt] = useState(0);
  useAskAgain(phase, error, setAttempt);
  const reload = useCallback(() => {
    setError(null);
    setPhase("loading");
    setAttempt((n) => n + 1);
  }, []);

  return { phase, setPhase, error, setError, attempt, reload };
}

function useInserts(live: Live | undefined, urls: Sources, upload: Services["upload"]) {
  const addBlock = (file: FileRef, label: string) => {
    const over = live && attach([file], live.session, live.editor, label);
    if (over) throw new PlainError(over);
  };
  const addPictures = useCallback(
    async (picked: File[], wanted?: () => boolean) => {
      if (!live || !picked.length) return;
      // Before anything goes up or in.
      const { fit, over } = roomIn(live.session, picked);
      const late = fit.length ? await putPictures(live, urls, fit, upload, wanted) : "";
      if (over || late) throw new PlainError([late, over].filter(Boolean).join(" "));
    },
    [live, urls, upload],
  );
  return { addBlock, addPictures };
}

export function useNote(artifactId: string | undefined, draftId: string | undefined, onLeave: () => void): Note {
  const { client, source, onChange, upload } = useServices();
  const scope = source?.id ?? "home";
  const host = useRef<HTMLDivElement>(null);
  const { phase, setPhase, error, setError, attempt, reload } = useLoading();
  const [{ view, title }, setShown] = useState<Pick<Note, "title"> & { view?: NoteView }>({ title: "" });
  const [live, setLive] = useState<Live>();
  const [says, tell] = useEditorSays();
  const [urls] = useState<Sources>(() => new Map());
  const leaveRef = useRef(onLeave);
  leaveRef.current = onLeave;

  useEffect(() => {
    let on = true;
    let stop = () => undefined as void;
    const news = listen(onChange);
    const begin = async () => {
      const onlyYou = artifactId ? undefined : notesStartPref.get() === "owner";
      const newId = artifactId || draftId ? undefined : newNoteHere();
      const [start, mod] = await Promise.all([startNote(client, scope, { artifactId, draftId, onlyYou, newId }), loadEditor()]);
      if (!on || !host.current) return start.release();
      const page = makePage({
        scope,
        host: host.current,
        start,
        mod,
        urls,
        show: (v, t) => on && setShown({ view: v, title: t }),
        ...tell,
        leave: () => leaveRef.current(),
      });
      stop = page.stop;
      news.to(page.session);
      tell.onVimMode(page.editor.vimMode());
      setLive(page);
      setPhase("ready");
    };
    begin().catch((e: unknown) => {
      if (!on) return;
      setError(e);
      setPhase("load-error");
    });
    return () => {
      on = false;
      news.stop();
      setLive(undefined);
      tell.onHistory(false, false);
      stop();
    };
  }, [client, scope, artifactId, draftId, attempt, urls, onChange, tell, setError, setPhase]);

  useWaysOut(live?.session);
  const owner = live?.session.hold.owner;
  usePictures(view?.files, live?.editor, urls, view?.status === "saved", owner && artifactId);

  const inserts = useInserts(live, urls, upload);
  const locked = () => !!live?.locked();
  return { phase, error, view, title, owner, host, editor: live?.editor, session: live?.session, locked, ...says, reload, ...inserts };
}
