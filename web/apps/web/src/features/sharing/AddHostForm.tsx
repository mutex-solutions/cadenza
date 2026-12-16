/** Add a share host: its address and a host key made on it, and an optional name. */
import { useState, type FormEvent } from "react";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function AddHostForm({ onAdded }: { onAdded: () => void }) {
  const { client } = useServices();
  const [url, setUrl] = useState("");
  const [key, setKey] = useState("");
  const [name, setName] = useState("");
  const add = useAction(async () => {
    await client.call("share-host-add", { body: { url: url.trim(), key: key.trim(), name: name.trim() } });
    setUrl("");
    setKey("");
    setName("");
    onAdded();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void add.run();
  };
  return (
    <form className="set-cell stack" onSubmit={submit} aria-label="Add a share host">
      <input
        className="cz-field"
        aria-label="Address of the share host"
        placeholder="https://cadenza.example.com"
        value={url}
        onChange={(e) => setUrl(e.target.value)}
      />
      <input className="cz-field" aria-label="Host key" placeholder="cz_hk_…" value={key} onChange={(e) => setKey(e.target.value)} />
      <input
        className="cz-field"
        aria-label="Host name"
        placeholder="Name (optional)"
        value={name}
        onChange={(e) => setName(e.target.value)}
      />
      <button type="submit" className="cz-btn primary" disabled={add.busy || !url.trim() || !key.trim()}>
        Add a share host
      </button>
      <ErrorText error={add.error} />
    </form>
  );
}
