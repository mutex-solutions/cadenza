import { useState, type FormEvent } from "react";
import type { InviteOutput } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/** Invite someone by email; with email off, the link to send yourself. */
export function InviteForm({ onSent }: { onSent: () => void }) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("member");
  const [sent, setSent] = useState<InviteOutput | null>(null);
  const [copied, setCopied] = useState(false);
  const [missing, setMissing] = useState(false);
  const invite = useAction(async () => {
    const out = await client.call("invite-create", { body: { email, role } });
    setSent(out);
    setCopied(false);
    setEmail("");
    onSent();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!email.trim()) {
      setMissing(true);
      return;
    }
    setMissing(false);
    void invite.run();
  };
  const copy = async () => {
    if (!sent) return;
    await navigator.clipboard?.writeText(sent.link);
    setCopied(true);
  };
  return (
    <form className="set-invite" onSubmit={submit} aria-label="Invite" noValidate>
      <div className="fld-row">
        <input
          className="field"
          type="email"
          aria-label="Email"
          placeholder="name@example.com"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <select className="select set-role" aria-label="Role" value={role} onChange={(e) => setRole(e.target.value)}>
          <option value="member">Member</option>
          <option value="admin">Admin</option>
        </select>
        <Button variant="pri" type="submit" busy={invite.busy}>
          Invite
        </Button>
      </div>
      {sent?.emailed && (
        <p className="set-note" role="status">
          Invite sent to {sent.email}
        </p>
      )}
      {sent && !sent.emailed && (
        <div className="set-box set-after-note" role="status">
          <p>Email is off on this server: send this link yourself. It works for 14 days.</p>
          <div className="fld-row">
            <code className="field mono set-code-line">{sent.link}</code>
            <Button small onClick={() => void copy()}>
              {copied ? "Copied" : "Copy"}
            </Button>
          </div>
        </div>
      )}
      {missing && (
        <p className="error" role="alert">
          Enter the email address to invite.
        </p>
      )}
      <ErrorText error={invite.error} />
    </form>
  );
}
