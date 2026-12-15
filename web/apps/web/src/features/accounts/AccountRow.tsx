import { accountActions, accountName, megabytes, roleLabel } from "@cadenza/app-state";
import type { Account, Me } from "@cadenza/app-transport/api";

export interface AccountRowProps {
  me: Me;
  account: Account;
  busy: boolean;
  onRole: (id: string, role: string) => void;
  onSuspend: (id: string, suspended: boolean) => void;
}

/** One account: who, what role, how much it stores, and what an admin may change. */
export function AccountRow({ me, account: a, busy, onRole, onSuspend }: AccountRowProps) {
  const can = accountActions(me, a);
  const name = accountName(a);
  const usage = `${a.usage.artifacts} artifacts · ${megabytes(a.usage.bytes)}`;
  return (
    <li className="row">
      <div style={{ flex: 1, minWidth: 0 }}>
        <strong>{a.id === me.owner_id ? `${name} (you)` : name}</strong>
        <div className="small muted">
          {roleLabel(a.role)}
          {a.suspended ? " · Suspended" : ""} · {usage}
        </div>
      </div>
      {can.setRole && (
        <button className="tool" disabled={busy} onClick={() => onRole(a.id, can.setRole ?? "member")}>
          {can.setRole === "admin" ? "Make admin" : "Make member"}
        </button>
      )}
      {can.suspend && (
        <button className={a.suspended ? "tool" : "tool bad"} disabled={busy} onClick={() => onSuspend(a.id, !a.suspended)}>
          {a.suspended ? "Lift suspension" : "Suspend"}
        </button>
      )}
    </li>
  );
}
