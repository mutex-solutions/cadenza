import { attachWords } from "@cadenza/app-state";
import "./attach.css";

/** Attach, and what Send waits for beside it: a place that is always there, so that nothing moves when the words change. */
export function AttachButton({ off, note, onClick }: { off: boolean; note?: string; onClick?: () => void }) {
  return (
    <div className="cz-attach-row">
      <button type="button" className="cz-btn" disabled={off} onClick={onClick}>
        <svg className="icon" width={16} height={16} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
          <path d="M20 11.5l-8.2 8.2a5 5 0 0 1-7.1-7.1l8.5-8.5a3.5 3.5 0 0 1 5 5l-8.5 8.4a2 2 0 0 1-2.8-2.8l7.8-7.8" />
        </svg>
        {attachWords.attach}
      </button>
      {note ? (
        <span className="cz-hint">{note}</span>
      ) : (
        <>
          <span className="cz-hint cz-attach-mouse">{attachWords.pasteOrDrop}</span>
          <span className="cz-hint cz-attach-touch">{attachWords.upTo}</span>
        </>
      )}
    </div>
  );
}
