// The app owns Save and navigation. Only the canvas and export know about the editor package.
import { useRef, useLayoutEffect, useEffect, useEffectEvent, useReducer, useState, useCallback } from "react";
import { LinkDialog } from "./LinkDialog.tsx";
import { ToolsStatus } from "./ToolsStatus.tsx";
import { composing, Icon } from "@cadenza/ui-web";
import { S } from "@cadenza/strings";
import { useAppTheme } from "../../../app/useAppTheme.ts";
import { useServices } from "../../../app/services.tsx";
import { useAskLeaving } from "../../../app/useAskLeaving.tsx";
import { loadDrawing } from "./loadDrawing.ts";
import { download, DrawingError } from "./scene.ts";
import { Session, type Start } from "./session.ts";
import { useRetryWhenBack } from "../useRetryWhenBack.ts";
import { lock } from "./unsavedDrawings.ts";
import { usePaper } from "./paper.ts";
import { useBoardFocus } from "./useBoardFocus.ts";
import { useLeaving } from "./useLeaving.ts";
import { DrawingChoices } from "./DrawingChoices.tsx";

const text = S.drawing;

function saveStatus(s: Session) {
  if (s.lost) return text.lost;
  if (s.conflict) return text.dirty;
  if (s.busy && !s.again) return s.slow ? text.slow : text.saving;
  if (s.draft.waits) return text.waits;
  if (s.offline) return text.offline;
  if (s.again) return text.again;
  if (!s.draft.id && !s.start.insert) return text.dirtyNew;
  if (s.dirty || !s.draft.version) return text.dirty;
  return `${text.saved} ${s.draft.version}`;
}

export default function DrawingEditor({
  start,
  close,
  denied,
  owner,
}: {
  start: Start;
  close: (id?: string, share?: boolean) => void;
  denied?: boolean;
  owner?: string;
}) {
  const theme = useAppTheme();
  const paper = usePaper();
  const app = useServices();
  const [, notify] = useReducer((n) => n + 1, 0);
  const [s] = useState(() => new Session(app, start, notify));
  const [engine, setEngine] = useState<Awaited<ReturnType<typeof loadDrawing>>>();
  const [claim, again] = useReducer((n) => n + 1, 0);
  const [attempt, retry] = useReducer((n) => n + 1, 0);
  const slot = s.store.name;
  const [url, link] = useState("");
  useEffect(() => {
    if (denied) {
      s.lost = true;
      s.stop();
      notify();
    }
  }, [denied, s]);
  const sendAgain = useCallback(() => {
    // One for a note goes in on Done: the person may be drawing on.
    if (!s.resume && !s.start.insert) void s.save();
  }, [s]);
  useRetryWhenBack(s.offline || s.again, sendAgain);
  const [held, setHeld] = useState(false);
  useEffect(
    () =>
      lock(slot, claim > 0, (active) => {
        s.blocked = !active;
        setHeld(active);
        if (!active) setEngine(undefined);
        notify();
      }),
    [s, slot, claim],
  );
  const gone = useLeaving(s, notify);
  // Done pressed again while a save hangs closes the editor: the first press must not close, and go somewhere, once more.
  const leave: typeof close = (...to) => {
    if (gone.current) return;
    gone.current = true;
    close(...to);
  };
  const toStored = useEffectEvent((id: string) => leave(id));
  useEffect(() => {
    if (!held || engine) return;
    if (s.became) {
      toStored(s.became);
      return;
    }
    const request = new AbortController();
    Promise.all([loadDrawing(request.signal), s.open(request.signal)]).then(
      ([e]) => {
        if (!request.signal.aborted) setEngine(e);
      },
      (e: unknown) => {
        if (!request.signal.aborted) {
          s.error = e instanceof DrawingError ? e.message : text.failed;
          notify();
        }
      },
    );
    return () => request.abort();
  }, [s, held, attempt, engine]);
  const { draft: d, conflict: c } = s;
  const leaving = useAskLeaving({
    loses: () => s.loses(),
    again: () => (s.start.insert || s.resume ? undefined : s.save(true)),
    why: S.leaving.drawing,
    download: () => download(s.draft.scene),
  });
  const { board, toBoard } = useBoardFocus(s.resume);
  const save = useRef<HTMLButtonElement>(null);
  const deciding = useRef(false);
  useLayoutEffect(() => {
    // Keep mine removes the focused choice and brings Save back.
    if (deciding.current && !c) save.current?.focus();
    deciding.current = !!c;
  }, [c]);
  const orAsk = async () => {
    if (await leaving.ask()) leave(s.draft.id);
  };
  const done = async (share = false) => {
    if (s.lost || s.blocked || s.resume) {
      leave(d.id);
      return;
    }
    if (s.slow) {
      s.keep();
      if (s.safe) leave(d.id);
      else await orAsk();
      return;
    }
    if ((await s.save(true)) && !s.dirty) leave(s.draft.id, share);
    else if (!share && (s.offline || s.again || s.draft.waits) && !s.error && s.safe) leave(s.draft.id);
    else await orAsk();
  };
  // The board has Escape for itself. Only while the note can't take the drawing does it leave, like Done.
  useLayoutEffect(() => {
    if (!s.draft.waits || url) return;
    const escape = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || composing(e) || (e.target as Element).closest?.("input, textarea, [role=menu]")) return;
      if (document.querySelector(".draw-page :is(.dropdown-menu, .popover, .Modal)")) return;
      e.preventDefault();
      e.stopImmediatePropagation();
      void done();
    };
    window.addEventListener("keydown", escape, true);
    return () => window.removeEventListener("keydown", escape, true);
  });
  const discard = () => {
    s.discard();
    leave(d.id);
  };
  const rejectPhoto = () => {
    s.error = text.inlinePhoto;
    notify();
  };
  const status = saveStatus(s);
  return (
    <>
      {leaving.question}
      <div className={c ? "draw-bar draw-deciding" : "draw-bar"}>
        <button className="cz-link draw-back" aria-label="Back" disabled={!!c} onClick={() => void done()}>
          <Icon name="back" size={24} />
        </button>
        {d.id || start.insert ? (
          <strong>{d.title}</strong>
        ) : (
          <input
            disabled={!engine || s.blocked || s.resume}
            aria-label="Title"
            placeholder={text.untitled}
            value={d.title}
            onChange={(e) => s.change(d.scene, e.target.value)}
          />
        )}
        {(engine || s.lost) && <span role="status">{status}</span>}
        {!start.insert && !c && !s.blocked && !s.lost && (
          <>
            <button
              ref={save}
              className="cz-btn primary"
              aria-disabled={s.busy || !s.dirty}
              onClick={(e) => {
                if (!s.busy && s.dirty) void s.save(true);
                // Pressed with a key, the button keeps the focus.
                if (e.detail) toBoard();
              }}
            >
              {text.save}
            </button>
            <button className="cz-link" disabled={s.busy || (!d.id && !s.dirty) || !!c || s.resume} onClick={() => void done(true)}>
              {text.share}
            </button>
          </>
        )}
        {start.insert && s.dirty && !s.resume && (
          <button className="cz-link" disabled={s.busy} onClick={discard}>
            {text.discard}
          </button>
        )}
        <button className="cz-btn" disabled={(s.busy && !s.slow) || !!c} onClick={() => void done()}>
          {text.done}
        </button>
      </div>
      {!engine && !s.blocked && !s.error && !s.lost && <ToolsStatus />}
      {s.error && (
        <div role="alert">
          {s.error}
          {!engine && (
            <button
              onClick={() => {
                s.error = "";
                retry();
              }}
            >
              {text.retry}
            </button>
          )}
        </div>
      )}
      {s.lost ? (
        <div role="alert">
          {owner || "The owner"} no longer lets you edit it. <button onClick={() => download(d.scene)}>{text.download}</button>
        </div>
      ) : s.blocked ? (
        <div role="alert">
          {text.busy} <button onClick={again}>{text.take}</button>
        </div>
      ) : (
        <>
          {(s.resume || c) && <DrawingChoices session={s} owner={owner} discard={discard} />}
          {url && <LinkDialog url={url} close={() => link("")} />}
          {engine && (
            <div
              className="draw-board"
              ref={board}
              inert={s.resume || !!url || (!!start.insert && s.busy)}
              onDropCapture={(e) => {
                if (!start.inline || !e.dataTransfer.files.length) return;
                e.preventDefault();
                e.stopPropagation();
                rejectPhoto();
              }}
            >
              <engine.Canvas
                rejectPhoto={start.inline ? rejectPhoto : undefined}
                theme={theme}
                paper={paper}
                scene={d.scene}
                change={(scene) => s.change(scene)}
                link={link}
                mark={s.refused}
              />
            </div>
          )}
        </>
      )}
    </>
  );
}
