/** Share → Send to a person: by @handle or email, here or through a share host. */
import { useState, type FormEvent } from "react";
import type { ShareHost } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function SendForm({
  id,
  hosts,
  version,
  onDone,
}: {
  id: string;
  hosts: ShareHost[];
  /** The round on screen to freeze; omitted means the latest. */
  version?: number;
  onDone: () => void;
}) {
  const { client } = useServices();
  const [to, setTo] = useState("");
  const [hostId, setHostId] = useState("");
  const send = useAction(async () => {
    await client.call("copy-send", { params: { id }, body: { to: to.trim(), host_id: hostId || undefined, version } });
    setTo("");
    onDone();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void send.run();
  };
  return (
    <form className="cz-dest" onSubmit={submit}>
      <div className="cz-dest-h">
        <b>Send to a person</b>
        <small>They get a read-only copy. Someone new gets a request first.</small>
      </div>
      <input
        className="cz-field"
        value={to}
        onChange={(e) => setTo(e.target.value)}
        placeholder="@handle or email"
        aria-label="Email or @handle"
      />
      {hosts.length > 0 && (
        <label>
          Via{" "}
          <select className="select" value={hostId} onChange={(e) => setHostId(e.target.value)}>
            <option value="">This server</option>
            {hosts.map((h) => (
              <option key={h.id} value={h.id}>
                {h.name}
              </option>
            ))}
          </select>
        </label>
      )}
      <button type="submit" className="cz-btn primary" disabled={send.busy || !to.trim()}>
        Send
      </button>
      <ErrorText error={send.error} />
    </form>
  );
}
