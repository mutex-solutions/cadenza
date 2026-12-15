import { useState } from "react";
import { copyText } from "./clipboard.ts";
import { Dialog } from "./ui/Dialog.tsx";

/**
 * Share (plan §3.10, §5.8). In Local mode the one way is a link on your own
 * server, which works where your server is reachable and only for you
 * signed in. Public links and sending to a person come with share hosts.
 */
export function ShareDialog({ title, link, onClose }: { title: string; link: string; onClose: () => void }) {
  const [copied, setCopied] = useState<boolean | null>(null);
  return (
    <Dialog title="Share" onClose={onClose}>
      <p className="cz-hint">Send “{title}” any way you like with its link.</p>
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
      <p className="cz-hint">Public links and sending to a person come with share hosts in a later version.</p>
    </Dialog>
  );
}
