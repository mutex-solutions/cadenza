import { noteWords, oldDraftLine, type OldDraft } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { MarkdownPreview } from "../editor/MarkdownPreview.tsx";

interface Choice {
  busy: boolean;
  error: unknown;
  /** use: the note goes on with the earlier draft; else that is discarded. */
  run: (use: boolean) => Promise<void>;
}

/** The strip about an older app's private draft on the note: Show, then the choice between using and discarding it. */
export function EarlierDraft({ old, shown, show, choice }: { old: OldDraft; shown: boolean; show: () => void; choice: Choice }) {
  const { resolveFile } = useServices();
  return (
    <div className="cz-note-strip" role="group" aria-label="Earlier draft">
      <p>
        {oldDraftLine(old.updatedAt)}{" "}
        {!shown && (
          <button type="button" className="cz-link" onClick={show}>
            {noteWords.show}
          </button>
        )}
      </p>
      {shown && (
        <>
          <div className="cz-note-old">
            <MarkdownPreview body={old.text.body} files={old.text.files} resolveFile={resolveFile} />
          </div>
          <div className="cz-ed-choices">
            <button type="button" className="cz-btn" disabled={choice.busy} onClick={() => void choice.run(true)}>
              {noteWords.useOld}
            </button>
            <button type="button" className="cz-btn" disabled={choice.busy} onClick={() => void choice.run(false)}>
              {noteWords.discardOld}
            </button>
          </div>
        </>
      )}
      <ErrorText error={choice.error} />
    </div>
  );
}
