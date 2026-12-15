/** The link to an artifact on your own server, with Copy link. */
import { useState } from "react";
import { copyText } from "../../app/clipboard.ts";

export function OwnLink({ link }: { link: string }) {
  const [copied, setCopied] = useState<boolean | null>(null);
  return (
    <div className="cz-dest">
      <div className="cz-dest-h">
        <b>Link on your server</b>
        <small>Works only where your server is reachable, like at home or on your VPN, and only when you're signed in.</small>
      </div>
      <div className="cz-inline-field">
        <input className="cz-field" readOnly value={link} aria-label="Link" onFocus={(e) => e.currentTarget.select()} />
        <button type="button" className="cz-btn primary" data-autofocus onClick={() => void copyText(link).then(setCopied)}>
          {copied ? "Copied" : "Copy link"}
        </button>
      </div>
      {copied === false && <p className="error">Your browser didn't allow copying. Select the link and copy it.</p>}
    </div>
  );
}
