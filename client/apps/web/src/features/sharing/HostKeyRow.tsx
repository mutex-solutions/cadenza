/** One server that publishes here: its name, which you can change, and Disconnect. */
import { useState } from "react";
import type { HostKey } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function HostKeyRow({ hostKey: k, onChanged }: { hostKey: HostKey; onChanged: () => void }) {
  const { client } = useServices();
  const [name, setName] = useState(k.label);
  const rename = useAction(async () => {
    const saved = await client.call("host-key-set", { params: { id: k.id }, body: { label: name } });
    setName(saved.label);
    onChanged();
  });
  const stop = useAction(async () => {
    await client.call("host-key-remove", { params: { id: k.id } });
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
        <ErrorText error={rename.error ?? stop.error} />
      </span>
      <button
        type="button"
        className="set-link bad"
        disabled={stop.busy}
        aria-label={`Disconnect ${k.label || "this server"}`}
        onClick={() => void stop.run()}
      >
        Disconnect
      </button>
    </li>
  );
}
