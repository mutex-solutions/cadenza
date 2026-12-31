/** A new link is shown once. The list contains only its history. */
import { PlainError } from "@cadenza/app-transport";
import { useState } from "react";
import type { InviteLink, InviteLinkOutput } from "@cadenza/app-transport/api";
import { Button, ErrorText, Select, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { InviteReceipt, inviteExpiry, linkReference } from "./InviteReceipt.tsx";

/** Who joined by a link. Its count keeps everybody who did; a deleted account has no name any more. */
function joinedLine({ joined, used }: InviteLink): string {
  const names = joined.filter(Boolean);
  const gone = used - names.length;
  return [names.join(", "), gone > 0 && `${gone} ${gone === 1 ? "account" : "accounts"} deleted since`].filter(Boolean).join(" · ");
}

interface MemberLinksProps {
  links: InviteLink[] | undefined;
  load: () => void;
  enabled: boolean;
  error: unknown;
}

export function MemberLinks({ links, load, enabled, error }: MemberLinksProps) {
  const { client } = useServices();
  const [people, setPeople] = useState("1");
  const [days, setDays] = useState("7");
  const [receipt, setReceipt] = useState<InviteLinkOutput>();
  const [ending, setEnding] = useState<string>();
  const make = useAction(async () => {
    const count = Number(people);
    if (!Number.isSafeInteger(count)) throw new PlainError("Enter a smaller number of people.");
    setReceipt(await client.call("invite-link-create", { body: { people: count, days: Number(days) } }));
    load();
  });
  const end = useAction(async (id: string) => {
    setEnding(id);
    await client.call("invite-link-end", { params: { id } });
    setReceipt((last) => (last?.id === id ? undefined : last));
    load();
  });
  return (
    <section className="set-section" aria-labelledby="member-links">
      <h2 className="set-lbl" id="member-links">
        Invite by link
      </h2>
      <div className="set-cells">
        <div className="set-form">
          {enabled ? (
            <form
              className="set-invite"
              onSubmit={(e) => {
                e.preventDefault();
                if (links) void make.run();
              }}
            >
              <p>No email needed. People join as members and sign back in with a passkey or recovery code.</p>
              <div className="adm-link-fields">
                <TextField label="People" required type="number" min="1" value={people} onChange={(e) => setPeople(e.target.value)} />
                <Select
                  label="Expires in"
                  options={[1, 7, 30].map((n) => ({ value: String(n), label: n === 1 ? "1 day" : `${n} days` }))}
                  value={days}
                  onChange={setDays}
                />
                <Button type="submit" variant="pri" disabled={!links} busy={make.busy || (!links && !error)}>
                  Create invite link
                </Button>
              </div>
              <ErrorText error={make.error} />
            </form>
          ) : (
            <p>Invite links are off while this server is SSO only.</p>
          )}
          <ErrorText error={error} onRetry={load} />
          {receipt && <InviteReceipt key={receipt.id} invite={receipt} />}
        </div>
      </div>
      {links && links.length > 0 && (
        <ul className="set-cells" aria-label="Invite links">
          {links.map((l) => (
            <li key={l.id} className="set-cell set-request">
              <span className="set-tx">
                <span className={l.ended ? "adm-link-ended" : "set-ink"}>Link {linkReference(l.id)}</span>
                <small>
                  {l.used} of {l.people} joined ·{" "}
                  {l.used === l.people ? "Full" : l.ended ? "Ended" : `expires ${inviteExpiry(l.expires_at)}`} · by {l.invited_by}
                </small>
                {joinedLine(l) && <small>Joined: {joinedLine(l)}</small>}
              </span>
              {!l.ended && (
                <Button
                  variant="link-danger"
                  aria-label={`End link ${linkReference(l.id)}`}
                  disabled={end.busy}
                  onClick={() => void end.run(l.id)}
                >
                  End link
                </Button>
              )}
              {ending === l.id && <ErrorText error={end.error} />}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
