import { PlainError } from "@cadenza/app-transport";
import { useState } from "react";
import { needsFreshSignIn, signInAgain } from "@cadenza/app-state";
import {
  accountActions,
  accountName,
  dayLabel,
  firstName,
  isDisabled,
  lastActiveLabel,
  quotaLabel,
  roleLabel,
  type AdminUser,
  usageLabel,
} from "@cadenza/app-state/web";
import type { Me } from "@cadenza/app-transport/api";
import { Button, Confirm, Dialog, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { TakeNameDialog } from "./TakeNameDialog.tsx";
import { QuotaDialog } from "./QuotaDialog.tsx";
import { useServices } from "../../app/services.tsx";

/**
 * One user, opened from Admin → Users. An admin acts on members, only the owner
 * on admins, and nobody on the owner or themselves.
 */
export function UserSheet({
  me,
  user: u,
  onClose,
  onChanged,
  go = (url) => location.assign(url),
}: {
  me: Me;
  user: AdminUser;
  onClose: () => void;
  onChanged: (message: string) => void;
  /** Leaves for the sign-in page; tests pass a spy. */
  go?: (url: string) => void;
}) {
  const { client } = useServices();
  const can = accountActions(me, u);
  const name = accountName(u);
  const disabled = isDisabled(u);
  const [action, setAction] = useState<"quota" | "name" | "delete" | null>(null);
  const [typed, setTyped] = useState("");
  const [stale, setStale] = useState(false);
  const confirmWord = u.email || u.id;
  const role = useAction(async (next: string) => {
    await client.call("account-role", { params: { id: u.id }, body: { role: next } });
    onChanged(`${name} is now ${next === "admin" ? "an admin" : "a member"}`);
  });
  const toggle = useAction(async () => {
    await client.call("account-suspend", { params: { id: u.id }, body: { suspended: !disabled } });
    onChanged(disabled ? `${name} can sign in again` : `${name} is suspended and signed out everywhere`);
  });
  const remove = async () => {
    if (typed.trim() !== confirmWord) throw new PlainError(`Type ${confirmWord} to delete this account.`);
    try {
      await client.call("account-remove", { params: { id: u.id }, body: { confirm: typed.trim() } });
    } catch (e) {
      setStale(needsFreshSignIn(e));
      throw e;
    }
    onChanged(`Deleted ${name} and everything they stored`);
  };
  const busy = role.busy || toggle.busy;
  if (action === "quota") return <QuotaDialog user={u} onClose={() => setAction(null)} onChanged={onChanged} />;
  if (action === "name") return <TakeNameDialog user={u} onClose={() => setAction(null)} onChanged={onChanged} />;
  if (action === "delete") {
    return (
      <Confirm
        disabled={typed.trim() !== confirmWord}
        title={`Delete ${name}?`}
        confirmLabel="Delete account"
        danger
        onClose={() => {
          setAction(null);
          setTyped("");
          setStale(false);
        }}
        onConfirm={remove}
      >
        <p>
          This removes their artifacts, files, shares, CLIs and sessions for good. Their email can join again later. You can&apos;t undo it.
        </p>
        <TextField label={`Type ${confirmWord} to confirm`} value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" />
        {stale && (
          <p className="dlg-hint">
            Deleting an account needs a sign-in from the last 10 minutes.{" "}
            <Button variant="link" onClick={() => void signInAgain(client, go, "/admin/users")}>
              Sign in again
            </Button>
          </p>
        )}
      </Confirm>
    );
  }
  return (
    <Dialog title={name} onClose={() => !busy && onClose()}>
      <dl className="set-details">
        <dt>Email</dt>
        <dd>{u.email || "None"}</dd>
        {u.handle && (
          <>
            <dt>@name</dt>
            <dd>@{u.handle}</dd>
          </>
        )}
        <dt>Role</dt>
        <dd>{roleLabel(u.role)}</dd>
        <dt>Status</dt>
        <dd>{disabled ? "Suspended: can't sign in" : "Active"}</dd>
        <dt>Joined</dt>
        <dd>{dayLabel(u.created_at)}</dd>
        {u.last_active_at != null && (
          <>
            <dt>Last active</dt>
            <dd>{lastActiveLabel(u.last_active_at).replace(/^Active /, "")}</dd>
          </>
        )}
        <dt>Usage</dt>
        <dd>{usageLabel(u.usage)}</dd>
        <dt>Artifact limit</dt>
        <dd>{quotaLabel(u.usage.max_artifacts, "artifacts")}</dd>
        <dt>Storage limit</dt>
        <dd>{quotaLabel(u.usage.max_bytes, "bytes")}</dd>
      </dl>
      {!can.setRole && !can.suspend && (
        <p className="dlg-hint">
          {u.id === me.owner_id ? "This is you. Your own account is in Settings." : "Only the owner can change this account."}
        </p>
      )}
      <div className="adm-sheet-actions">
        {can.setRole && (
          <Button block disabled={busy} busy={role.busy} onClick={() => void role.run(can.setRole ?? "member")}>
            {can.setRole === "admin" ? "Make admin" : "Make member"}
          </Button>
        )}
        {can.suspend && (
          <Button block disabled={busy} busy={toggle.busy} onClick={() => void toggle.run()}>
            {disabled ? `Unsuspend ${firstName(name)}` : `Suspend ${firstName(name)}`}
          </Button>
        )}
        {can.suspend && (
          <>
            <Button block disabled={busy} onClick={() => setAction("quota")}>
              Edit limits
            </Button>
            {u.handle && (
              <Button block disabled={busy} onClick={() => setAction("name")}>
                {/* One text: Safari doesn't break a long name inside a line made of two. */}
                {`Remove the name @${u.handle}`}
              </Button>
            )}
            <Button block disabled={busy} variant="danger" onClick={() => setAction("delete")}>
              Delete account
            </Button>
          </>
        )}
      </div>
      <ErrorText error={role.error ?? toggle.error} />
    </Dialog>
  );
}
