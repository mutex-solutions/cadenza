/*
 * /signin?other=1&return=…: an invitation for another email leads here. Signed in as before, the person signs out first:
 * company SSO would connect the other account to this one, and a link alone must never sign anybody out.
 */
import { AuthPage, Button, useAction } from "@cadenza/ui-web";
import { useAskSignOut } from "../../app/useAskSignOut.tsx";

export function OtherAccount({ onSignOut, onStay }: { onSignOut: () => Promise<void>; onStay: () => void }) {
  const out = useAction(onSignOut);
  const leaving = useAskSignOut(() => out.run());
  return (
    <AuthPage title="Use another account?">
      <p className="auth-lede">You are signed out here first. Then sign in with the other account.</p>
      <Button variant="pri" block busy={out.busy} onClick={leaving.ask}>
        Sign out and continue
      </Button>
      <Button block onClick={onStay}>
        Stay signed in
      </Button>
      {leaving.question}
    </AuthPage>
  );
}
