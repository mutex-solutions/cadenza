/** A link with Copy beside it. When the browser can't copy, the link is selected and the row says which keys to press. */
import { useRef, useState } from "react";
import { copyKeysHint, copyText, selectText } from "../../app/clipboard.ts";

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
  const [copied, setCopied] = useState<boolean | null>(null);
  const field = useRef<HTMLInputElement>(null);
  const copy = async () => {
    const ok = await copyText(link);
    setCopied(ok);
    onCopied?.();
    if (!ok && field.current) selectText(field.current);
  };
  return (
    <>
      <div className="cz-linkrow">
        <input ref={field} className="mono" readOnly value={link} aria-label={label} onFocus={(e) => e.currentTarget.select()} />
        <button type="button" data-share-start={start || undefined} onClick={() => void copy()}>
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      {/* Always there, so a screen reader hears it change. */}
      <p className={copied === false ? "cz-hint" : "sr-only"} role="status">
        {copied === false ? `The link is selected. ${copyKeysHint()}` : copied && "Copied"}
      </p>
    </>
  );
}
