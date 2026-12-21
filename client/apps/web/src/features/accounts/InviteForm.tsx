import { useState, type FormEvent } from "react";
import { validEmail } from "@cadenza/app-state";
import type { InviteOutput } from "@cadenza/app-transport/api";
import { Button, ErrorText, Select, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/**
 * Invite someone by email; with email off, the link to send yourself. Only the
 * owner may invite an admin (the server refuses the rest).
 */
export function InviteForm({ onSent, owner = false }: { onSent: (invite: InviteOutput) => void; owner?: boolean }) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("member");
  const [invalid, setInvalid] = useState(false);
  const invite = useAction(async () => {
    const out = await client.call("invite-create", { body: { email, role } });
    setEmail("");
    onSent(out);
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!validEmail(email)) {
      setInvalid(true);
      return;
    }
    setInvalid(false);
    void invite.run();
  };
  return (
    <form className="set-invite" onSubmit={submit} aria-label="Invite" noValidate>
      <div className="fld-row">
        <TextField type="email" label="Email" placeholder="name@example.com" value={email} onChange={(e) => setEmail(e.target.value)} />
        {owner && (
          <Select
            label="Role"
            options={[
              { value: "member", label: "Member" },
              { value: "admin", label: "Admin" },
            ]}
            value={role}
            onChange={setRole}
          />
        )}
        <Button variant="pri" type="submit" busy={invite.busy}>
          Invite
        </Button>
      </div>
      {invalid && (
        <p className="error" role="alert">
          Enter a valid email address to invite.
        </p>
      )}
      <ErrorText error={invite.error} />
    </form>
  );
}
