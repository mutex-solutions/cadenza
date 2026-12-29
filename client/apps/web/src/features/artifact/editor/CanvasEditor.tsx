import { useContext, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import {
  DraftConflict,
  draftConflictWords,
  DraftMoved,
  onceSeen,
  type InFront,
  prefixLine,
  wrapSelection,
  type DraftChoice,
  type Edit,
  readersLine,
  showDeleted,
  tooLong,
} from "@cadenza/app-state";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { draftsChanged } from "../../../app/drafts.ts";
import { draftPath, navigate, PathBase } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { artifactPath } from "../paths.ts";
import "../ui/ui.css";
import "../artifact.css";
import { AttachedFiles } from "./AttachedFiles.tsx";
import { MarkdownPreview } from "./MarkdownPreview.tsx";
import { useReaders } from "./useReaders.ts";
import { useDraft } from "./useDraft.ts";
import type { DraftStatus } from "./useStartingDraft.ts";

const tab: InFront = {
  now: () => document.visibilityState === "visible",
  onChange: (f) => {
    document.addEventListener("visibilitychange", f);
    return () => document.removeEventListener("visibilitychange", f);
  },
};

const MODES = ["write", "preview"] as const;
const CHOICES: DraftChoice[] = ["both", "mine", "theirs"];

const STATUS: Record<DraftStatus, string> = {
  loading: "Loading…",
  "load-error": "Couldn't load the draft.",
  clean: "Private draft. Agents see it only after you publish.",
  restored: "Draft restored. Agents see it only after you publish.",
  saving: "Saving…",
  saved: "Draft saved. Agents see it only after you publish.",
  error: "Not saved.",
  conflict: "Not saved until you choose which text to keep.",
};

/** The canvas editor: an autosaved private draft, and Publish, which makes the next version agents can read. */
export default function CanvasEditor({ id, draftId }: { id?: string; draftId?: string }) {
  const base = useContext(PathBase);
  const { library, toaster, resolveFile } = useServices();
  const draft = useDraft(id, draftId);
  const long = tooLong(draft.error);
  // Once it is a new canvas, it gets a new canvas's readers, not those of the one it began as.
  const { readers, confirm } = useReaders(draft.canvas);
  const [mode, setMode] = useState<"write" | "preview">("write");
  const area = useRef<HTMLTextAreaElement>(null);
  const titleBox = useRef<HTMLInputElement>(null);
  const top = useRef<HTMLSpanElement>(null);
  const root = useRef<HTMLDivElement>(null);
  const tabs = useRef<HTMLDivElement>(null);
  const { title, body } = draft.content;
  const ready = draft.status !== "loading" && draft.status !== "load-error";
  const { question } = draft;

  useLayoutEffect(() => {
    // A new canvas starts at its title; an edit starts at the top, so a phone's keyboard doesn't cover the text.
    // Whoever is on Preview or Cancel by the time it has loaded stays there.
    if (ready && !root.current?.contains(document.activeElement)) (id ? top : titleBox).current?.focus();
  }, [id, ready]);

  const onTabKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const at = { ArrowLeft: 0, Home: 0, ArrowRight: 1, End: 1 }[e.key];
    if (at === undefined || e.ctrlKey || e.metaKey || e.altKey) return;
    e.preventDefault();
    setMode(MODES[at] ?? "write");
    tabs.current?.querySelectorAll<HTMLElement>("[role=tab]")[at]?.focus();
  };

  const apply = (f: (e: Edit) => Edit) => {
    const t = area.current;
    if (!t || locked) return;
    const next = f({ text: t.value, start: t.selectionStart, end: t.selectionEnd });
    draft.change({ body: next.text });
    requestAnimationFrame(() => {
      t.focus();
      t.setSelectionRange(next.start, next.end);
    });
  };

  const publish = useAction(async () => {
    await confirm();
    const out = await draft.publish();
    library.returned(out.artifact_id);
    navigate(base + artifactPath(out.artifact_id));
  });
  const { told } = draft;
  // An effect: it runs once the message is on the screen, and never in an editor that was left.
  useEffect(() => (publish.error instanceof DraftMoved ? onceSeen(tab, told) : undefined), [publish.error, told]);
  const leave = () => navigate(id ? base + artifactPath(id) : "/");
  // A save that fails here is kept for when the editor opens again (useDraft).
  const close = async () => {
    if (draft.publishing) return;
    await draft.flush().catch(() => undefined);
    leave();
  };
  const discard = useAction(async () => {
    try {
      const gone = await draft.discard();
      if (gone) showDeleted(gone, (text, undo) => toaster.show(text, undo), draftsChanged);
    } catch (e) {
      // Changed elsewhere: the editor stays open to choose.
      if (e instanceof DraftConflict) return;
      toaster.show("Couldn't discard the draft. Open the editor and try again.");
    }
    leave();
  });
  const choose = useAction(async (choice: DraftChoice) => {
    const kept = await draft.choose(choice);
    if (!kept) return;
    toaster.show(draftConflictWords.kept);
    navigate(base + draftPath(kept));
  });
  // What is typed while a draft is being thrown away would go with it.
  const locked = !ready || draft.publishing || discard.busy || choose.busy;
  const empty = !title.trim() && !body.trim() && draft.content.files.length === 0;

  return (
    <div className="cz-editor" ref={root}>
      <header className="cz-art-nav">
        <button type="button" className="cz-link" disabled={draft.publishing} onClick={() => void close()}>
          Cancel
        </button>
        <span className="cz-mid" role="heading" aria-level={1} tabIndex={-1} ref={top}>
          {draft.canvas ? "Edit note" : "New note"}
        </span>
        <button
          type="button"
          className="cz-btn primary"
          disabled={empty || publish.busy || locked || !!question}
          onClick={() => void publish.run()}
        >
          Publish
        </button>
        {/* Beside the button, which stays in view: a long text puts everything under it off the screen. */}
        <ErrorText error={publish.error instanceof DraftConflict ? null : publish.error} />
        {question && (
          <div className="cz-ed-question">
            <p aria-live="polite">{question}</p>
            <div className="cz-ed-choices" role="group" aria-label={question}>
              {CHOICES.map((c) => (
                <Button key={c} disabled={choose.busy} onClick={() => void choose.run(c)}>
                  {draftConflictWords[c]}
                </Button>
              ))}
            </div>
          </div>
        )}
        <ErrorText error={choose.error instanceof DraftConflict ? null : choose.error} />
      </header>
      <div className="cz-col">
        <input
          ref={titleBox}
          className="cz-ed-title"
          aria-label="Title"
          placeholder="Untitled note"
          value={title}
          disabled={locked}
          onChange={(e) => draft.change({ title: e.target.value })}
        />
        {/* eslint-disable-next-line jsx-a11y/interactive-supports-focus -- its tabs take focus, one at a time */}
        <div className="cz-rounds" role="tablist" aria-label="Write or preview" ref={tabs} onKeyDown={onTabKey}>
          {MODES.map((m) => (
            <button key={m} type="button" role="tab" aria-selected={mode === m} tabIndex={mode === m ? 0 : -1} onClick={() => setMode(m)}>
              {m === "write" ? "Write" : "Preview"}
            </button>
          ))}
        </div>
        {mode === "write" ? (
          <>
            <div className="cz-ed-tools" role="toolbar" aria-label="Formatting">
              <button type="button" disabled={locked} onClick={() => apply((e) => prefixLine(e, "## "))}>
                Heading
              </button>
              <button type="button" disabled={locked} onClick={() => apply((e) => wrapSelection(e, "**", "**", "bold"))}>
                Bold
              </button>
              <button type="button" disabled={locked} onClick={() => apply((e) => prefixLine(e, "- "))}>
                List
              </button>
            </div>
            <textarea
              ref={area}
              className="cz-ed-body"
              aria-label="Body"
              placeholder="Write in Markdown. Use the bar above for headings, lists and files."
              value={body}
              disabled={locked}
              onChange={(e) => draft.change({ body: e.target.value })}
            />
          </>
        ) : (
          <MarkdownPreview body={body} files={draft.content.files} resolveFile={resolveFile} saved={draft.status === "saved"} />
        )}
        <AttachedFiles files={draft.content.files} onChange={(files) => draft.change({ files })} disabled={locked} />
        <p className="cz-hint" role="status">
          {STATUS[draft.status]}
          {draft.status === "error" && !long && (
            <>
              {" "}
              <button type="button" className="cz-link" onClick={() => void draft.flush().catch(() => undefined)}>
                Try again
              </button>
            </>
          )}
          {draft.status === "load-error" && (
            <>
              {" "}
              <button type="button" className="cz-link" onClick={() => draft.reload()}>
                Try again
              </button>
            </>
          )}{" "}
          {ready && !question && draft.hasDraft() && (
            <button type="button" className="cz-link" disabled={locked} onClick={() => void discard.run()}>
              Discard draft
            </button>
          )}
        </p>
        {readers !== undefined && <p className="cz-hint">{readersLine(readers)}</p>}
        <ErrorText error={publish.error ? null : long || draft.error} />
      </div>
    </div>
  );
}
