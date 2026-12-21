import { useState } from "react";
import { Icon } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { ApproveDevice } from "./ApproveDevice.tsx";

/** Settings → Clients on a server people sign in to: where a new phone or browser's code is typed, as its wait screen says. */
export function ApproveDeviceEntry({ say }: { say: (message: string) => void }) {
  const [approving, setApproving] = useState(false);
  return (
    <section className="set-section" aria-labelledby="set-approve-device">
      <h3 id="set-approve-device" className="set-lbl">
        Phones and browsers
      </h3>
      <ul className="set-cells">
        <li>
          <button type="button" className="set-cell set-add" onClick={() => setApproving(true)}>
            <Icon name="plus" size={18} />
            Approve a phone or browser
          </button>
        </li>
      </ul>
      <p className="set-note">
        The ones signed in to your account are listed under <Link to="/settings/account">Account</Link>.
      </p>
      {approving && (
        <ApproveDevice
          onClose={() => setApproving(false)}
          onDone={(message) => {
            setApproving(false);
            say(message);
          }}
        />
      )}
    </section>
  );
}
