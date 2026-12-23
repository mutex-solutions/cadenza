/**
 * The owner's way in on a server that signs in with company SSO only, for when the provider is down: the server
 * lets the owner, and nobody else, use the other ways. It stays behind a link, since everyone else needs SSO.
 */
import { useState } from "react";
import type { Output } from "@cadenza/app-transport";
import { Button, Icon } from "@cadenza/ui-web";
import { CodeForm } from "./CodeForm.tsx";
import { EmailForm } from "./EmailForm.tsx";
import { PasswordForm } from "./PasswordForm.tsx";

export function OwnerSignin({
  sso,
  returnTo,
  legal,
  passkey,
  onDone,
}: {
  /** The company SSO's name, for everyone else. */
  sso: string;
  returnTo?: string;
  legal?: Output<"version">["legal"];
  /** Signs in with a passkey; canUse is false where this page can't use one. */
  passkey: { canUse: boolean; busy: boolean; run: () => void };
  onDone: () => void;
}) {
  const [open, setOpen] = useState(false);
  if (!open) {
    return (
      <Button variant="link" onClick={() => setOpen(true)}>
        Owner sign-in
      </Button>
    );
  }
  return (
    <>
      <p className="msg owner-note">Only the owner of this server can sign in here. Everyone else uses {sso}.</p>
      {passkey.canUse && (
        <>
          <Button block icon={<Icon name="passkey" size={18} />} busy={passkey.busy} onClick={passkey.run}>
            Continue with a passkey
          </Button>
          <div className="or">or</div>
        </>
      )}
      <EmailForm returnTo={returnTo} legal={legal} onDone={onDone} />
      <PasswordForm folded onDone={onDone} onSecondFactor={passkey.run} />
      <CodeForm onDone={onDone} />
    </>
  );
}
