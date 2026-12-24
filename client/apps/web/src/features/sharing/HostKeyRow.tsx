/** One source that publishes here: its name, which you can change, and Disconnect after asking. */
import { useState } from "react";
import type { HostKey } from "@cadenza/app-transport/api";
import { Confirm } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { NameField } from "./NameField.tsx";

export function HostKeyRow({ hostKey: k, onChanged }: { hostKey: HostKey; onChanged: () => void }) {
  const { client } = useServices();
  const [asking, setAsking] = useState(false);
  return (
    <li className="set-cell">
      <span className="set-tx">
        <NameField
          value={k.label}
          label={`Name of ${k.label || "this source"}`}
          placeholder="Name this source"
          save={async (label) => {
            await client.call("host-key-set", { params: { id: k.id }, body: { label } });
            onChanged();
          }}
        />
      </span>
      <button type="button" className="set-link bad" aria-label={`Disconnect ${k.label || "this source"}`} onClick={() => setAsking(true)}>
        Disconnect
      </button>
      {asking && (
        <Confirm
          title={`Disconnect ${k.label || "this source"}?`}
          confirmLabel="Disconnect"
          danger
          onConfirm={async () => {
            await client.call("host-key-remove", { params: { id: k.id } });
            onChanged();
          }}
          onClose={() => setAsking(false)}
        >
          This connection will no longer let the source publish or send copies. The copies it already made stay.
        </Confirm>
      )}
    </li>
  );
}
