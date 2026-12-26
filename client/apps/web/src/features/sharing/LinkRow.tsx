/** A link with Copy beside it. When the browser can't copy, the link is selected and the row says which keys to press. */
import { useRef } from "react";
import { copyKeysHint } from "../../app/clipboard.ts";
import { useCopy } from "../../app/useCopy.ts";

export function LinkRow({
  link,
  label = "Link",
  start,
  onCopied,
}: {
  link: string;
  label?: string;
  /** Share starts on this link: its Copy takes the focus. */
  start?: boolean;
  onCopied?: () => void;
}) {
  const field = useRef<HTMLInputElement>(null);
  const { copied, presses, copy } = useCopy(link, field);
  return (
    <>
      <div className="cz-linkrow">
        <input ref={field} className="mono" readOnly value={link} aria-label={label} onFocus={(e) => e.currentTarget.select()} />
        <button type="button" data-share-start={start || undefined} onClick={() => void copy().then(onCopied)}>
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      {/* Always there, so a screen reader hears it change. */}
      <p className={copied === false ? "cz-hint" : "sr-only"} role="status">
        <span key={presses}>{copied === false ? `The link is selected. ${copyKeysHint()}` : copied && "Copied"}</span>
      </p>
    </>
  );
}
