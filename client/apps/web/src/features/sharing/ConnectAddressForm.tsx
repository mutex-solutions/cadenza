/** The address of a Public source to connect; Get a code starts the connection. */
import { useState, type FormEvent } from "react";
import { Button, ErrorText, TextField } from "@cadenza/ui-web";

export function ConnectAddressForm({
  onStart,
  busy,
  error,
  onCancel,
}: {
  onStart: (url: string) => void;
  busy: boolean;
  error: unknown;
  onCancel: () => void;
}) {
  const [url, setUrl] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (url.trim()) onStart(url.trim());
  };
  return (
    <form className="set-form" onSubmit={submit} aria-label="Connect a source" noValidate>
      <TextField
        label="Address of the source"
        type="url"
        placeholder="https://cadenza.example.com"
        hint="The address you open it at in a browser. It must be a Public server."
        value={url}
        onChange={(e) => setUrl(e.target.value)}
        // eslint-disable-next-line jsx-a11y/no-autofocus -- opened on purpose: typing starts here
        autoFocus
      />
      <ErrorText error={error} />
      <div className="btn-row">
        <Button onClick={onCancel}>Cancel</Button>
        <Button variant="pri" type="submit" busy={busy} disabled={!url.trim()}>
          Get a code
        </Button>
      </div>
    </form>
  );
}
