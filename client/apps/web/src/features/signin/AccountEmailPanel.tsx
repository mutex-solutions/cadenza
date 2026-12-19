import { useState } from "react";
import type { Me } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/** Settings → Sign-in: a pending address waiting for its verification link. */
export function AccountEmailPanel({ me }: { me: Me | null }) {
  const { client } = useServices();
  const [done, setDone] = useState("");
  const resend = useAction(async () => {
    await client.call("email-verify-resend");
    setDone(`Verification email sent to ${me?.pending_email ?? "your pending address"}`);
  });
  if (!me?.pending_email) return null;
  return (
    <section className="set-section" aria-labelledby="account-email-title">
      <h2 id="account-email-title" className="set-lbl">
        Email
      </h2>
      <ul className="set-cells">
        <li className="set-cell">
          <span className="set-tx">
            Waiting for you to verify {me.pending_email}
            <small>Check your inbox for the link.{me.email ? ` Sign-in email: ${me.email}.` : ""}</small>
          </span>
          <button type="button" className="set-link" onClick={() => void resend.run()} disabled={resend.busy}>
            Resend verification email
          </button>
        </li>
      </ul>
      {done && (
        <p className="set-note" role="status">
          {done}
        </p>
      )}
      <ErrorText error={resend.error} />
    </section>
  );
}
