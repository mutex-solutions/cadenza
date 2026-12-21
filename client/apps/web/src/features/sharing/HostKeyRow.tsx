/** One server that publishes here: its name, which you can change, and Disconnect after asking. */
import { useState } from "react";
import type { HostKey } from "@cadenza/app-transport/api";
import { Confirm, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function HostKeyRow({ hostKey: k, onChanged }: { hostKey: HostKey; onChanged: () => void }) {
  const { client } = useServices();
  const [name, setName] = useState(k.label);
  const [asking, setAsking] = useState(false);
  const rename = useAction(async () => {
    const saved = await client.call("host-key-set", { params: { id: k.id }, body: { label: name } });
    setName(saved.label);
    onChanged();
  });
  return (
    <li className="set-cell">
      <span className="set-tx">
        <input
          className="field set-name"
          aria-label={`Name of ${k.label || "this server"}`}
          placeholder="Name this server"
          maxLength={80}
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
          onBlur={() => (name.trim() && name.trim() !== k.label ? void rename.run() : setName(k.label))}
        />
        <ErrorText error={rename.error} />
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
