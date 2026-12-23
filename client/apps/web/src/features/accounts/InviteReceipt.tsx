import type { InviteOutput } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useRef, useState } from "react";
import { copyKeysHint, copyText, selectText } from "../../app/clipboard.ts";

/** The server only returns the link once, when an invite is created or resent. */
export function InviteReceipt({ invite, resent }: { invite: InviteOutput; resent?: boolean }) {
  const [copied, setCopied] = useState(false);
  const line = useRef<HTMLElement>(null);
  const copy = useAction(async () => {
    if (await copyText(invite.link)) return setCopied(true);
    // The browser refused: select the link and say which keys copy it, rather than show a TypeError.
    if (line.current) selectText(line.current);
    throw new Error(`The link is selected. ${copyKeysHint()}`);
  });
  if (invite.emailed)
    return (
      <p className="set-note" role="status">
        {resent ? "Sent a new invite to" : "Invite sent to"} {invite.email}
      </p>
    );
  return (
    <div className="set-box set-after-note" role="status">
      <p>The invite email failed. You can copy the link. Joining still requires a sign-in email.</p>
      <div className="fld-row">
        <code ref={line} className="field mono set-code-line">
          {invite.link}
        </code>
        <Button small busy={copy.busy} onClick={() => void copy.run()}>
          {copied ? "Copied" : "Copy"}
        </Button>
      </div>
      <ErrorText error={copy.error} />
    </div>
  );
}
