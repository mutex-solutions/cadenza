import { useState, type FormEvent } from "react";
import type { InviteOutput } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";

/** Invite someone by email; with email off, the link to send yourself. */
export function InviteForm({ onSent }: { onSent: () => void }) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("member");
  const [sent, setSent] = useState<InviteOutput | null>(null);
  const [copied, setCopied] = useState(false);
  const invite = useAction(async () => {
    const out = await client.call("invite-create", { body: { email, role } });
    setSent(out);
    setCopied(false);
    setEmail("");
    onSent();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (email.trim()) void invite.run();
  };
  const copy = async () => {
    if (!sent) return;
    await navigator.clipboard?.writeText(sent.link);
    setCopied(true);
  };
  return (
    <form className="stack" onSubmit={submit} aria-label="Invite">
      <div className="row">
        <input
          type="email"
          aria-label="Email"
          placeholder="name@example.com"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          style={{ flex: 1, minWidth: "12rem" }}
        />
        <select aria-label="Role" value={role} onChange={(e) => setRole(e.target.value)}>
          <option value="member">Member</option>
          <option value="admin">Admin</option>
        </select>
        <button className="primary" type="submit" disabled={invite.busy || !email.trim()}>
          Invite
        </button>
      </div>
      {sent?.emailed && (
        <p className="small" role="status">
          Invite sent to {sent.email}
        </p>
      )}
      {sent && !sent.emailed && (
        <div className="notice" role="status">
          <p className="small">Email is off on this server: send this link yourself. It works for 14 days.</p>
          <div className="row">
            <code className="mono small" style={{ flex: 1, overflowWrap: "anywhere" }}>
              {sent.link}
            </code>
            <button type="button" className="tool" onClick={() => void copy()}>
              {copied ? "Copied" : "Copy"}
            </button>
          </div>
        </div>
      )}
      <ErrorText error={invite.error} />
    </form>
  );
}
