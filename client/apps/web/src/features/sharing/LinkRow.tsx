/** A link with Copy beside it. When the browser can't copy, the link is selected and the row says which keys to press. */
import { useRef } from "react";
import { copyKeysHint } from "../../app/clipboard.ts";
import { useCopy } from "../../app/useCopy.ts";

export function LinkRow({
  link,
  label = "Link",
  start,
  waits,
  check,
  quiet,
  onCopied,
}: {
  link: string;
  label?: string;
  /** Share starts on this link: its Copy takes the focus. */
  start?: boolean;
  /** The link is still asked for: nothing to copy yet. */
  waits?: boolean;
  /** The link lets nobody in now, so its Copy is not what to press. */
  check?: () => Promise<unknown>;
  quiet?: boolean;
  onCopied?: () => void;
}) {
  const field = useRef<HTMLInputElement>(null);
  const { copied, presses, copy } = useCopy(link, field);
  const press = async () => {
    if (check && !(await check())) return;
    await copy();
    onCopied?.();
  };
  return (
    <>
      <div className="cz-linkrow">
        <input ref={field} className="mono" readOnly value={link} aria-label={label} onFocus={(e) => e.currentTarget.select()} />
        <button
          type="button"
          data-quiet={quiet || undefined}
          data-share-start={start || undefined}
          disabled={waits}
          onClick={() => void press()}
        >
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
