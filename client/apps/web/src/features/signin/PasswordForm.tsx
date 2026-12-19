import { useState, type FormEvent } from "react";
import { Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/**
 * The password, shown only where the server still allows it (a server
 * upgraded from v0.1, or an admin turned it on). Behind a link when the page
 * has other ways in (`folded`). When it needs a passkey too, onSecondFactor
 * asks for one.
 */
export function PasswordForm({ folded, onDone, onSecondFactor }: { folded?: boolean; onDone: () => void; onSecondFactor: () => void }) {
  const { client } = useServices();
  const [open, setOpen] = useState(!folded);
  const [password, setPassword] = useState("");
  const [empty, setEmpty] = useState(false);
  const [needPasskey, setNeedPasskey] = useState(false);
  const login = useAction(async () => {
    const out = await client.call("login", { body: { password } });
    if (out.second_factor) {
      setNeedPasskey(true);
      onSecondFactor();
      return;
    }
    onDone();
  });
  if (!open) {
    return (
      <Button variant="link" onClick={() => setOpen(true)}>
        Sign in with a password
      </Button>
    );
  }
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setEmpty(!password);
    if (password) void login.run();
  };
  return (
    <form className="form auth-more" onSubmit={submit} noValidate>
      <TextField
        id="signin-pw"
        label="Password"
        type="password"
        autoComplete="current-password"
        value={password}
        error={empty ? "Enter your password." : undefined}
        onChange={(e) => setPassword(e.target.value)}
        // eslint-disable-next-line jsx-a11y/no-autofocus -- opened on purpose: typing starts here
        autoFocus={folded}
      />
      <Button block type="submit" busy={login.busy}>
        Sign in with the password
      </Button>
      {needPasskey && (
        <p className="msg" role="status">
          Now confirm with your passkey.
        </p>
      )}
      <ErrorText error={login.error} />
    </form>
  );
}
