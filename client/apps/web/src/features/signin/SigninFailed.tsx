/* /signin?error=…: a sign-in that failed on the way back, e.g. connecting company SSO, for somebody who is signed in already. */
import { useState } from "react";
import { AuthPage, Button } from "@cadenza/ui-web";

export function SigninFailed({ onStay }: { onStay: () => void }) {
  const [error] = useState(() => new URLSearchParams(location.search).get("error"));
  return (
    <AuthPage title="That sign-in didn't work">
      <p className="error" role="alert">
        {error}
      </p>
      <p className="auth-lede">You are still signed in as before.</p>
      <Button variant="pri" block onClick={onStay}>
        Back to Cadenza
      </Button>
    </AuthPage>
  );
}
