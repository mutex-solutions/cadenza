import { useState } from "react";
import { Dialog, Icon } from "@cadenza/ui-web";
import { SecurityEntries } from "./SecurityEntries.tsx";

/** Settings → Account: the row that opens your account's security log. */
export function SecurityLog() {
  const [open, setOpen] = useState(false);
  return (
    <section className="set-section" aria-label="Security log">
      <ul className="set-cells set-after-note">
        <li>
          <button type="button" className="set-cell" onClick={() => setOpen(true)}>
            <span className="set-tx">
              Security log
              <small>Sign-ins, failures, invites and setting changes.</small>
            </span>
            <span className="set-chev" aria-hidden="true">
              <Icon name="chev" size={18} />
            </span>
          </button>
        </li>
      </ul>
      {open && (
        <Dialog title="Security log" onClose={() => setOpen(false)}>
          <SecurityEntries />
        </Dialog>
      )}
    </section>
  );
}
