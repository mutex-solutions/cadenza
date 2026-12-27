import { useCallback, useEffect, useState } from "react";
import {
  type AdminUser,
  accountName,
  dayLabel,
  filterUsers,
  isDisabled,
  lastActiveLabel,
  roleLabel,
  usageLabel,
} from "@cadenza/app-state/web";
import type { Invite, InviteOutput, Me } from "@cadenza/app-transport/api";
import { Button, Dialog, ErrorText, Icon, TextField } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useLatest } from "../../app/useLatest.ts";
import { initials } from "@cadenza/app-state";
import { Link } from "../../app/router.tsx";
import { InviteForm } from "./InviteForm.tsx";
import { InviteReceipt } from "./InviteReceipt.tsx";
import { UserSheet } from "./UserSheet.tsx";

/** Admin → Users: everyone on the server with their role, activity and usage (never content). */
export function UsersSection({ me }: { me: Me }) {
  const { client } = useServices();
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [invites, setInvites] = useState<Invite[]>([]);
  const [error, setError] = useState<unknown>(null);
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState<string | null>(null);
  const [sent, setSent] = useState<InviteOutput | null>(null);
  const [links, setLinks] = useState(false);
  const [inviting, setInviting] = useState(false);
  const [done, setDone] = useState("");
  const begin = useLatest();
  const load = useCallback(() => {
    // Only the newest refresh lands: a slow earlier list never undoes a role change or a disable.
    const latest = begin();
    setError(null);
    client.call("accounts").then(
      (r) => latest() && setUsers(r.accounts),
      (e: unknown) => {
        if (!latest()) return;
        setUsers(null);
        setError(e);
      },
    );
    if (me.mode === "public")
      client.call("invites").then(
        (r) => {
          if (latest()) {
            setInvites(r.invites);
            setLinks(Array.isArray(r.links));
          }
        },
        () => latest() && setInvites([]),
      );
  }, [client, me.mode, begin]);
  useEffect(load, [load]);
  const shown = filterUsers(users ?? [], query);
  const pending = filterUsers(
    invites.map((i) => ({ ...i, name: "" })),
    query,
  );
  const openUser = users?.find((u) => u.id === open) ?? null;
  const changed = (message: string) => {
    setOpen(null);
    setDone(message);
    load();
  };
  return (
    <section className="set-section" aria-labelledby="users-title">
      <h2 id="users-title" className="sr-only">
        Users
      </h2>
      <div className="adm-bar adm-search">
        <TextField
          label="Search"
          type="search"
          placeholder="Name, @name or email"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          autoComplete="off"
        />
        {me.mode === "public" && (
          <Button variant="pri" icon={<Icon name="plus" size={18} />} onClick={() => setInviting(true)}>
            Invite
          </Button>
        )}
      </div>
      {done && (
        <p className="set-hint" role="status">
          {done}
        </p>
      )}
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {!error && users === null && <p className="set-hint">Loading…</p>}
      {users && (
        <ul className="set-cells adm-users" aria-label="Users">
          {shown.map((u) => {
            const you = u.id === me.owner_id;
            const name = accountName(u);
            // Two people may have the same name: the email tells them apart.
            const label = [name, u.name && u.email, u.role].filter(Boolean).join(", ");
            return (
              <li key={u.id}>
                <button type="button" className="set-cell" onClick={() => setOpen(u.id)} aria-label={label}>
                  <span className={`set-acc-badge${you ? " me" : ""}`} aria-hidden="true">
                    {you ? "ME" : initials(name)}
                  </span>
                  <span className="set-tx">
                    <span className="set-ink">{you ? `${name} (you)` : name}</span>
                    {(u.handle || (u.name && u.email)) && (
                      <small>{[u.handle && `@${u.handle}`, u.name && u.email].filter(Boolean).join(" · ")}</small>
                    )}
                    <small>
                      {isDisabled(u) && (
                        <>
                          <span className="adm-off">Suspended</span> ·{" "}
                        </>
                      )}
                      {roleLabel(u.role).split(":")[0]}
                      <span className="adm-more"> · joined {dayLabel(u.created_at)}</span>
                      {u.last_active_at != null && ` · ${lastActiveLabel(u.last_active_at)}`}
                    </small>
                    <small className="adm-more">{usageLabel(u.usage)}</small>
                  </span>
                  <span className="set-chev" aria-hidden="true">
                    <Icon name="chev" size={18} />
                  </span>
                </button>
              </li>
            );
          })}
          {pending.map((i) => (
            <li key={i.id} className="set-cell">
              <span className="set-acc-badge" aria-hidden="true">
                {initials(i.email)}
              </span>
              <span className="set-tx">
                <span className="set-ink">{i.email}</span>
                <small>
                  {i.role === "admin" ? "Admin" : "Member"} · invited {dayLabel(i.created_at)} by {i.invited_by}
                </small>
              </span>
            </li>
          ))}
          {shown.length === 0 && pending.length === 0 && (
            <li className="set-cell">
              <span className="set-tx">
                <small>{query ? `No one matches “${query}”.` : "No one yet."}</small>
              </span>
            </li>
          )}
        </ul>
      )}
      <p className="set-note">Admins never see anyone&apos;s content, only what is reported to them.</p>
      {openUser && <UserSheet me={me} user={openUser} onClose={() => setOpen(null)} onChanged={changed} />}
      {inviting && (
        <Dialog
          title="Invite someone"
          onClose={() => {
            setInviting(false);
            setSent(null);
          }}
        >
          <InviteForm
            owner={me.role === "owner"}
            onSent={(out) => {
              setSent(out);
              load();
            }}
          />
          {sent && <InviteReceipt key={sent.id} invite={sent} />}
          {links && (
            <p className="dlg-hint">
              No email? <Link to="/admin/invites">Invite by link</Link>
            </p>
          )}
        </Dialog>
      )}
    </section>
  );
}
