/** The link to an artifact on your own server, with Copy link. */
import { useState } from "react";
import { Icon } from "@cadenza/ui-web";
import { copyText } from "../../app/clipboard.ts";

export function OwnLink({ link }: { link: string }) {
  const [copied, setCopied] = useState<boolean | null>(null);
  return (
    <div className="cz-dest">
      <div className="cz-dest-h">
        <span className="ico" aria-hidden="true">
          <Icon name="link" size={19} />
        </span>
        <span className="tx">
          <b>Link on your server</b>
          <small>Works only where your server is reachable, like at home or on your VPN, and only when you're signed in.</small>
        </span>
      </div>
      <div className="cz-linkrow">
        <input className="mono" readOnly value={link} aria-label="Link" onFocus={(e) => e.currentTarget.select()} />
        <button type="button" data-autofocus onClick={() => void copyText(link).then(setCopied)}>
          {copied ? "Copied" : "Copy link"}
        </button>
      </div>
      {copied === false && <p className="error">Your browser didn't allow copying. Select the link and copy it.</p>}
    </div>
  );
}
