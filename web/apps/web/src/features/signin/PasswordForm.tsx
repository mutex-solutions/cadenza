import { useState, type FormEvent } from "react";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";

/**
 * The password, shown only where the server still allows it (a server
 * upgraded from v0.1, or an admin turned it on). When it needs a passkey too,
 * onSecondFactor asks for one.
 */
export function PasswordForm({ onDone, onSecondFactor }: { onDone: () => void; onSecondFactor: () => void }) {
  const { client } = useServices();
  const [password, setPassword] = useState("");
  const [needPasskey, setNeedPasskey] = useState(false);
  const login = useAction(async () => {
    // The server answers with a SigninOutput; the spec still names it LoginOutput.
    const out = (await client.call("login", { body: { password } })) as { second_factor?: string };
    if (out.second_factor) {
      setNeedPasskey(true);
      onSecondFactor();
      return;
    }
    onDone();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void login.run();
  };
  return (
    <form onSubmit={submit}>
      <div className="field">
        <label htmlFor="signin-pw">Password</label>
        <input
          id="signin-pw"
          type="password"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
      </div>
      <button className="wide" type="submit" disabled={login.busy || !password}>
        Sign in with the password
      </button>
      {needPasskey && (
        <p className="small" role="status">
          Now confirm with your passkey.
        </p>
      )}
      <ErrorText error={login.error} />
    </form>
  );
}
