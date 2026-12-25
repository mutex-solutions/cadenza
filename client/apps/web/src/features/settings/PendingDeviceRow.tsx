import { pendingDetail } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { PendingDevice } from "@cadenza/app-transport/api";
import { SpokenCode } from "../../app/SpokenCode.tsx";
import type { PendingDevices } from "./usePendingDevices.ts";

/**
 * A phone or browser waiting to connect: what asked and when, the code it shows, to check before approving, and the
 * warning that approving hands over full access.
 */
export function PendingDeviceRow({ request: p, actions }: { request: PendingDevice; actions: PendingDevices }) {
  return (
    <li className="set-cell set-request">
      <span className="set-tx">
        <span className="set-wrap">
          <b>{p.name}</b> wants to connect.
        </span>
        <small>
          Shows code <SpokenCode className="mono set-req-code" code={p.code} />
        </small>
        <small>{pendingDetail(p)}</small>
        <small className="set-req-warn">{S.settings.approveWarning}</small>
      </span>
      <span className="set-actions">
        <button
          className="btn sm"
          type="button"
          disabled={actions.busy}
          aria-label={`Deny ${p.name}`}
          onClick={() => void actions.deny.run(p.code, p.name)}
        >
          Deny
        </button>
        <button
          type="button"
          className="btn pri sm"
          disabled={actions.busy}
          aria-label={`Approve ${p.name}`}
          onClick={() => void actions.approve.run(p.code)}
        >
          Approve
        </button>
      </span>
    </li>
  );
}
