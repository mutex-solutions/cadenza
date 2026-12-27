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
  children,
  said,
  picker,
}: {
  attached: Attached;
  off: boolean;
  needsWords: boolean;
  children: ReactNode;
  said?: string;
  picker?: ReactNode;
}) {
  const input = useRef<HTMLInputElement>(null);
  /** The lost file that Add again is about. */
  const instead = useRef<string>(undefined);
  const count = attached.files.length;
  const open = (lost?: string, accept = "") => {
    instead.current = lost;
    if (input.current) {
      input.current.accept = accept;
      input.current.click();
    }
  };
  return (
    <div className="cz-attach">
      {attached.files.length > 0 && (
        <Suspense fallback={null}>
          <AttachedFiles attached={attached} off={off} onAddAgain={open} />
        </Suspense>
      )}
      <div className="cz-attach-row">
        <button
          type="button"
          className="cz-icon-btn cz-clip"
          aria-label={attachWords.clip(count)}
          title={attachWords.clip(count)}
          disabled={off}
          onClick={() => open()}
        >
          <svg className="icon" width={20} height={20} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path d="M20 11.5l-8.2 8.2a5 5 0 0 1-7.1-7.1l8.5-8.5a3.5 3.5 0 0 1 5 5l-8.5 8.4a2 2 0 0 1-2.8-2.8l7.8-7.8" />
          </svg>
          {count > 0 && <span aria-hidden="true">{count}</span>}
        </button>
        <button
          type="button"
          className="cz-icon-btn"
          aria-label={attachWords.library}
          title={attachWords.library}
          disabled={off}
          onClick={() => open(undefined, "image/*,video/*")}
        >
          <svg className="icon" width={20} height={20} viewBox="0 0 24 24" aria-hidden="true">
            <path d="M3 4h18v16H3zM3 17l5-5 4 4 4-5 5 6" />
            <circle cx="9" cy="9" r="1" />
          </svg>
        </button>
        {picker}
        <span className="cz-hint">{attachNote(attached.files, needsWords)}</span>
        {children}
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
