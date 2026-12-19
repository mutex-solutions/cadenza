import { accountActions, accountName, megabytes, roleLabel } from "@cadenza/app-state";
import type { Account, Me } from "@cadenza/app-transport/api";

export interface AccountRowProps {
  me: Me;
  account: Account;
  busy: boolean;
  onRole: (id: string, role: string) => void;
  onSuspend: (id: string, suspended: boolean) => void;
}

/** Two letters for an account's badge: "MT" for Mai Tran. */
function initials(name: string): string {
  const parts = name.split(/[\s@._-]+/).filter(Boolean);
  return ((parts[0]?.[0] ?? "?") + (parts[1]?.[0] ?? "")).toUpperCase();
}

/** One account: who, what role, how much it stores, and what an admin may change. */
export function AccountRow({ me, account: a, busy, onRole, onSuspend }: AccountRowProps) {
  const can = accountActions(me, a);
  const name = accountName(a);
  const you = a.id === me.owner_id;
  const n = a.usage.artifacts;
  const usage = `${n} ${n === 1 ? "artifact" : "artifacts"} · ${megabytes(a.usage.bytes)}`;
  return (
    <li className="set-cell">
      <span className={`set-acc-badge${you ? " me" : ""}`} aria-hidden="true">
        {you ? "ME" : initials(name)}
      </span>
      <span className="set-tx">
        <span className="set-ink">{you ? `${name} (you)` : name}</span>
        <small>
          {roleLabel(a.role)}
          {a.suspended ? " · Suspended" : ""} · {usage}
        </small>
      </span>
      {can.setRole && (
        <button type="button" className="set-link" disabled={busy} onClick={() => onRole(a.id, can.setRole ?? "member")}>
          {can.setRole === "admin" ? "Make admin" : "Make member"}
        </button>
      )}
      {can.suspend && (
        <button
          type="button"
          className={`set-link${a.suspended ? "" : " bad"}`}
          disabled={busy}
          onClick={() => onSuspend(a.id, !a.suspended)}
        >
          {a.suspended ? "Lift suspension" : "Suspend"}
        </button>
      )}
    </li>
  );
}
