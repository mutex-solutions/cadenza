import type { InviteOutput } from "@cadenza/app-transport/api";
import { Button, ErrorText } from "@cadenza/ui-web";
import { useRef } from "react";
import { copyKeysHint } from "../../app/clipboard.ts";
import { useCopy } from "../../app/useCopy.ts";

/** The server only returns the link once, when an invite is created or resent. */
export function InviteReceipt({ invite, resent }: { invite: InviteOutput; resent?: boolean }) {
  const line = useRef<HTMLElement>(null);
  const { copied, presses, copy } = useCopy(invite.link, line);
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
        <Button small onClick={() => void copy()}>
          <span key={presses}>{copied ? "Copied" : "Copy"}</span>
        </Button>
      </div>
      <ErrorText key={presses} error={copied === false && new Error(`The link is selected. ${copyKeysHint()}`)} />
    </div>
  );
}
