/** A link with Copy link beside it; says so when the browser won't copy. */
import { useState } from "react";
import { copyText } from "../../app/clipboard.ts";

export function LinkRow({ link, label = "Link", focusFirst }: { link: string; label?: string; focusFirst?: boolean }) {
  const [copied, setCopied] = useState<boolean | null>(null);
  return (
    <>
      <div className="cz-linkrow">
        <input className="mono" readOnly value={link} aria-label={label} onFocus={(e) => e.currentTarget.select()} />
        <button type="button" data-autofocus={focusFirst ? true : undefined} onClick={() => void copyText(link).then(setCopied)}>
          {copied ? "Copied" : "Copy link"}
        </button>
      </div>
      {copied === false && <p className="error">Your browser didn't allow copying. Select the link and copy it.</p>}
    </>
  );
}
