import type { InviteOutput } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useState } from "react";

/** The server only returns the link once, when an invite is created or resent. */
export function InviteReceipt({ invite, resent }: { invite: InviteOutput; resent?: boolean }) {
  const [copied, setCopied] = useState(false);
  const copy = useAction(async () => {
    await navigator.clipboard.writeText(invite.link);
    setCopied(true);
  });
  if (invite.emailed)
    return (
      <p className="set-note" role="status">
        {resent ? "Sent a new invite to" : "Invite sent to"} {invite.email}
      </p>
    );
  return (
    <div className="set-box set-after-note" role="status">
      <p>Email is off on this server: send this link yourself. It works for 14 days.</p>
      <div className="fld-row">
        <code className="field mono set-code-line">{invite.link}</code>
        <Button small busy={copy.busy} onClick={() => void copy.run()}>
          {copied ? "Copied" : "Copy"}
        </Button>
      </div>
      <ErrorText error={copy.error} />
    </div>
  );
}
