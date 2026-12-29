import { PlainError } from "@cadenza/app-transport";
import type { InviteLinkOutput, InviteOutput } from "@cadenza/app-transport/api";
import { Button, ErrorText } from "@cadenza/ui-web";
import { useRef } from "react";
import { copyKeysHint } from "../../app/clipboard.ts";
import { useCopy } from "../../app/useCopy.ts";

/** A label from the public history ID, never the secret URL. */
export function linkReference(id: string) {
  return id.slice(-8);
}

export function inviteExpiry(ms: number) {
  return new Date(ms).toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}

/** The server only returns the link once, when an invite is created or resent. */
export function InviteReceipt({ invite, resent }: { invite: InviteOutput | InviteLinkOutput; resent?: boolean }) {
  const line = useRef<HTMLElement>(null);
  const { copied, presses, copy } = useCopy(invite.link, line);
  const who = "emailed" in invite && `${invite.email} as ${invite.role === "admin" ? "Admin" : "Member"}`;
  if ("emailed" in invite && invite.emailed)
    return (
      <p className="set-note" role="status">
        {resent ? "Sent a new invite to" : "Invite sent to"} {who}
      </p>
    );
  return (
    <div className="set-box set-after-note">
      <p role="status">
        {who
          ? `The invite email to ${who} failed. You can copy the link. Joining still requires a sign-in email.`
          : `Link ${linkReference(invite.id)}, shown only now. Anyone with it can join as a member.`}
      </p>
      <div className="fld-row">
        <code ref={line} className="field mono set-code-line">
          {invite.link}
        </code>
        <Button small onClick={() => void copy()}>
          <span key={presses}>{copied ? "Copied" : "Copy"}</span>
        </Button>
      </div>
      {/* Beside the address, not around it: a change around it would read out the whole link again. */}
      <span className="sr-only" aria-live="polite">
        {copied && <span key={presses}>The link is copied.</span>}
      </span>
      <ErrorText key={presses} error={copied === false && new PlainError(`The link is selected. ${copyKeysHint()}`)} />
    </div>
  );
}
