/* /signin?error=…: a sign-in that failed on the way back, e.g. connecting company SSO, for somebody who is signed in already. */
import { useState } from "react";
import { S } from "@cadenza/strings";
import { AuthPage, Button } from "@cadenza/ui-web";
import { failedWords } from "./failedWords.ts";

const T = S.companySignin;

export function SigninFailed({ onStay }: { onStay: () => void }) {
  const [error] = useState(() => failedWords(location.search));
  return (
    <AuthPage title="That sign-in didn't work">
      <p className="error" role="alert">
        {error === T.failedOther ? T.failedAgain : error}
      </p>
      <p className="auth-lede">{T.stillIn}</p>
      <Button variant="pri" block onClick={onStay}>
        Back to Cadenza
      </Button>
    </AuthPage>
  );
}
