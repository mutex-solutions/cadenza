import { Suspense, useRef, type ReactNode } from "react";
import { attachNote, attachWords } from "@cadenza/app-state";
import { lazy } from "../../../app/lazy.ts";
import type { Attached } from "./useAttached.ts";
import "./attach.css";

const load = () => import("./AttachedFiles.tsx");
const AttachedFiles = lazy(() => load().then((m) => ({ default: m.AttachedFiles })));
const AttachNotes = lazy(() => load().then((m) => ({ default: m.AttachNotes })));

/**
 * Attach, what Send waits for beside it, and the files attached so far. The button and its line are there from the start
 * and stay, so that nothing moves; the rest loads later. needsWords: the files can't go alone. said: what the form says
 * went wrong.
 */
export function AttachRow({
  attached,
  off,
  needsWords,
  said,
  picker,
}: {
  attached: Attached;
  off: boolean;
  needsWords: boolean;
  said?: string;
  picker?: ReactNode;
}) {
  const input = useRef<HTMLInputElement>(null);
  /** The lost file that Add again is about. */
  const instead = useRef<string>(undefined);
  // Keep the wrapped line above Send when the upload finishes beside the artifact picker.
  const note = attachNote(attached.files, needsWords) ?? (picker && attached.files.length ? attachWords.upTo : undefined);
  const open = (lost?: string) => {
    instead.current = lost;
    input.current?.click();
  };
  return (
    <div className="cz-attach">
      {attached.files.length > 0 && (
        <Suspense fallback={null}>
          <AttachedFiles attached={attached} off={off} onAddAgain={open} />
        </Suspense>
      )}
      <div className="cz-attach-row">
        <button type="button" className="cz-btn" disabled={off} onClick={() => open()}>
          <svg className="icon" width={16} height={16} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path d="M20 11.5l-8.2 8.2a5 5 0 0 1-7.1-7.1l8.5-8.5a3.5 3.5 0 0 1 5 5l-8.5 8.4a2 2 0 0 1-2.8-2.8l7.8-7.8" />
          </svg>
          {attachWords.attach}
        </button>
        {picker}
        {note ? (
          <span className="cz-hint">{note}</span>
        ) : (
          !picker && (
            <>
              <span className="cz-hint cz-attach-mouse">{attachWords.pasteOrDrop}</span>
              <span className="cz-hint cz-attach-touch">{attachWords.upTo}</span>
            </>
          )
        )}
      </div>
      <input
        ref={input}
        type="file"
        multiple
        hidden
        aria-label={attachWords.attach}
        onChange={(e) => {
          const picked = e.target.files ? [...e.target.files] : [];
          e.target.value = "";
          attached.add(picked, instead.current);
          instead.current = undefined;
        }}
      />
      <Suspense fallback={null}>
        <AttachNotes attached={attached} said={said} />
      </Suspense>
    </div>
  );
}
