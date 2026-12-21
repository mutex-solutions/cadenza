/** One server that publishes here: its name, which you can change, and Disconnect after asking. */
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
          label={`Name of ${k.label || "this server"}`}
          placeholder="Name this server"
          save={async (label) => {
            await client.call("host-key-set", { params: { id: k.id }, body: { label } });
            onChanged();
          }}
        />
      </span>
      <button type="button" className="set-link bad" aria-label={`Disconnect ${k.label || "this server"}`} onClick={() => setAsking(true)}>
        Disconnect
      </button>
      {asking && (
        <Confirm
          title={`Disconnect ${k.label || "this server"}?`}
          confirmLabel="Disconnect"
          danger
          onConfirm={async () => {
            await client.call("host-key-remove", { params: { id: k.id } });
            onChanged();
          }}
          onClose={() => setAsking(false)}
        >
          It can&apos;t publish here any more. The copies it already made stay.
        </Confirm>
      )}
    </li>
  );
}
