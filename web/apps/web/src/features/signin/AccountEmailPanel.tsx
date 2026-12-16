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
    <section className="panel" aria-labelledby="account-email-title">
      <h2 id="account-email-title">Email</h2>
      <p className="small">Waiting for you to verify {me.pending_email}. Check your inbox for the link.</p>
      {me.email && <p className="small muted">Sign-in email: {me.email}</p>}
      <div className="row" style={{ marginTop: 12 }}>
        <button onClick={() => void resend.run()} disabled={resend.busy}>
          Resend verification email
        </button>
      </div>
      <p className="small" role="status">
        {done}
      </p>
      <ErrorText error={resend.error} />
    </section>
  );
}
