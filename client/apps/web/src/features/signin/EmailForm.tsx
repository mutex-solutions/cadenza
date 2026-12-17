import { useState, type FormEvent } from "react";
import { emailLinkSent, looksLikeEmail } from "@cadenza/app-state";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { rememberReturn } from "./returnPath.ts";

/** "Email me a sign-in link": the answer never says whether the account exists. */
export function EmailForm({ returnTo }: { returnTo?: string } = {}) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [msg, setMsg] = useState<{ text: string; bad: boolean } | null>(null);
  const send = useAction(async (addr: string) => {
    await client.call("email-link", { body: { email: addr } });
    rememberReturn(returnTo);
    setMsg({ text: emailLinkSent(addr), bad: false });
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!looksLikeEmail(email)) {
      setMsg({ text: "Enter an email like you@acme.dev", bad: true });
      return;
    }
    setMsg(null);
    void send.run(email.trim());
  };
  return (
    <form onSubmit={submit} noValidate>
      <div className="field">
        <label htmlFor="signin-email">Email</label>
        <input
          id="signin-email"
          type="email"
          autoComplete="username webauthn"
          placeholder="you@acme.dev"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
      </div>
      <button className="wide" type="submit" disabled={send.busy}>
        Email me a sign-in link
      </button>
      {msg && (
        <p className={msg.bad ? "error" : "small"} role="status">
          {msg.text}
        </p>
      )}
      <ErrorText error={send.error} />
    </form>
  );
}
