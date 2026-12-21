/** A link with Copy beside it. When the browser can't copy, the link is selected and the row says which keys to press. */
import { useRef, useState } from "react";
import { copyKeysHint, copyText, selectText } from "../../app/clipboard.ts";

export function LinkRow({ link, label = "Link", focusFirst }: { link: string; label?: string; focusFirst?: boolean }) {
  const [copied, setCopied] = useState<boolean | null>(null);
  const field = useRef<HTMLInputElement>(null);
  const copy = async () => {
    const ok = await copyText(link);
    setCopied(ok);
    if (!ok && field.current) selectText(field.current);
  };
  return (
    <>
      <div className="cz-linkrow">
        <input ref={field} className="mono" readOnly value={link} aria-label={label} onFocus={(e) => e.currentTarget.select()} />
        <button type="button" data-autofocus={focusFirst ? true : undefined} onClick={() => void copy()}>
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      {copied === false && (
        <p className="cz-hint" role="status">
          The link is selected. {copyKeysHint()}
        </p>
      )}
    </>
  );
}
