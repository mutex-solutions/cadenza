import { useState, type FormEvent } from "react";
import { validEmail } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { InviteOutput } from "@cadenza/app-transport/api";
import { Button, ErrorText, Select, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const START = "member";

/** The server said no to this invite, so trying it again as it is won't help. */
const refused = (e: unknown) => e instanceof ApiError && e.status >= 400 && e.status < 500 && ![401, 408, 429].includes(e.status);

/**
 * Invite someone by email. Only the owner may invite an admin. A role is for one invite: the next one starts as a
 * member again, and only the same invite, tried again, keeps what was chosen.
 */
export function InviteForm({ onSent, owner = false }: { onSent: (invite: InviteOutput) => void; owner?: boolean }) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState(START);
  const [invalid, setInvalid] = useState(false);
  const invite = useAction(async () => {
    const out = await client.call("invite-create", { body: { email, role } }).catch((e: unknown) => {
      if (refused(e)) setRole(START);
      throw e;
    });
    setEmail("");
    setRole(START);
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
