import { useState, type FormEvent } from "react";
import { Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/** Sign in with a recovery code, behind a link so it doesn't crowd the page. */
export function CodeForm({ onDone }: { onDone: () => void }) {
  const { client } = useServices();
  const [open, setOpen] = useState(false);
  const [code, setCode] = useState("");
  const [empty, setEmpty] = useState(false);
  const use = useAction(async () => {
    await client.call("recovery-signin", { body: { code } });
    onDone();
  });
  if (!open) {
    return (
      <Button variant="link" onClick={() => setOpen(true)}>
        Use a recovery code
      </Button>
    );
  }
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setEmpty(!code.trim());
    if (code.trim()) void use.run();
  };
  return (
    <form className="form auth-more" onSubmit={submit} noValidate>
      <TextField
        id="signin-code"
        label="Recovery code"
        mono
        autoComplete="one-time-code"
        placeholder="k3vq7-m2zxa"
        value={code}
        error={empty ? "Enter one of your recovery codes." : undefined}
        onChange={(e) => setCode(e.target.value)}
        // eslint-disable-next-line jsx-a11y/no-autofocus -- opened on purpose: typing starts here
        autoFocus
      />
      <Button block type="submit" busy={use.busy}>
        Sign in with the code
      </Button>
      <ErrorText error={use.error} />
    </form>
  );
}
