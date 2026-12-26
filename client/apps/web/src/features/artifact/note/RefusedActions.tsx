import { S } from "@cadenza/strings";
import { copyText } from "../../../app/clipboard.ts";
import { useServices } from "../../../app/services.tsx";

/** Actions for kept words that cannot go out automatically. */
export function RefusedActions({ text, discard, save }: { text: () => string; discard: () => void; save: () => void }) {
  const { toaster } = useServices();
  return (
    <div className="cz-send cz-note-actions">
      <button type="button" className="cz-btn" onClick={discard}>
        {S.member.deleteWords}
      </button>
      <button
        type="button"
        className="cz-btn primary"
        onClick={() => void copyText(text()).then((ok) => toaster.show(ok ? S.toast.copied : S.toast.copyBlocked))}
      >
        Copy
      </button>
      <button type="button" className="cz-btn" onClick={save}>
        Save
      </button>
    </div>
  );
}
