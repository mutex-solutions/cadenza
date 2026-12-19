/** Add a share host: its address and a host key made on it, and an optional name; behind "Add a share host". */
import { useState, type FormEvent } from "react";
import { Button, ErrorText, Icon, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function AddHostForm({ onAdded }: { onAdded: () => void }) {
  const { client } = useServices();
  const [open, setOpen] = useState(false);
  const [url, setUrl] = useState("");
  const [key, setKey] = useState("");
  const [name, setName] = useState("");
  const [problem, setProblem] = useState<string>();
  const add = useAction(async () => {
    await client.call("share-host-add", { body: { url: url.trim(), key: key.trim(), name: name.trim() } });
    setUrl("");
    setKey("");
    setName("");
    setOpen(false);
    onAdded();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const why = !url.trim() ? "Enter the share host's address." : !key.trim() ? "Enter a host key made on that server." : undefined;
    setProblem(why);
    if (!why) void add.run();
  };
  if (!open) {
    return (
      <li>
        <button type="button" className="set-cell set-add" onClick={() => setOpen(true)}>
          <Icon name="plus" size={18} />
          Add a share host
        </button>
      </li>
    );
  }
  return (
    <li>
      <form className="set-form" onSubmit={submit} aria-label="Add a share host" noValidate>
        <TextField
          label="Address of the share host"
          type="url"
          placeholder="https://cadenza.example.com"
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          // eslint-disable-next-line jsx-a11y/no-autofocus -- opened on purpose: typing starts here
          autoFocus
        />
        <TextField
          label="Host key"
          mono
          placeholder="cz_hk_…"
          hint="Made in Settings → Host keys on that server."
          value={key}
          onChange={(e) => setKey(e.target.value)}
        />
        <TextField label="Name (optional)" placeholder="Acme share host" value={name} onChange={(e) => setName(e.target.value)} />
        {problem && (
          <p className="error" role="alert">
            {problem}
          </p>
        )}
        <ErrorText error={add.error} />
        <div className="btn-row">
          <Button onClick={() => setOpen(false)}>Cancel</Button>
          <Button variant="pri" type="submit" busy={add.busy}>
            Add a share host
          </Button>
        </div>
      </form>
    </li>
  );
}
