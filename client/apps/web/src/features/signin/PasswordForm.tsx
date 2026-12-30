import { useState, type FormEvent } from "react";
import { newId } from "@cadenza/app-state/web";
import { Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/** The password, shown only where the server still allows it (upgraded from v0.1, or turned on by an admin). */
export function PasswordForm({ folded, onDone, onSecondFactor }: { folded?: boolean; onDone: () => void; onSecondFactor: () => void }) {
  const { client } = useServices();
  const [open, setOpen] = useState(!folded);
  const [password, setPassword] = useState("");
  const [empty, setEmpty] = useState(false);
  const [needPasskey, setNeedPasskey] = useState(false);
  // The browser may send the request again by itself: with its number it stays one sign-in.
  const [retryId] = useState(newId);
  const login = useAction(async () => {
    const out = await client.call("login", { body: { password, retry_id: retryId } });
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
      <ErrorText error={login.error} />
      <Button variant={folded ? "sec" : "pri"} block type="submit" busy={login.busy}>
        Sign in with the password
      </Button>
      {needPasskey && (
        <p className="msg" role="status">
          Now confirm with your passkey.
        </p>
      )}
    </form>
  );
}
