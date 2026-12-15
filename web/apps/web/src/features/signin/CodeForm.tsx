import { useState, type FormEvent } from "react";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";

/** Sign in with a recovery code, behind a link so it doesn't crowd the page. */
export function CodeForm({ onDone }: { onDone: () => void }) {
  const { client } = useServices();
  const [open, setOpen] = useState(false);
  const [code, setCode] = useState("");
  const use = useAction(async () => {
    await client.call("recovery-signin", { body: { code } });
    onDone();
  });
  if (!open) {
    return (
      <button className="linkbtn small" onClick={() => setOpen(true)}>
        Use a recovery code
      </button>
    );
  }
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void use.run();
  };
  return (
    <form onSubmit={submit}>
      <div className="field">
        <label htmlFor="signin-code">Recovery code</label>
        <input
          id="signin-code"
          autoComplete="one-time-code"
          placeholder="k3vq7-m2zxa"
          value={code}
          onChange={(e) => setCode(e.target.value)}
        />
      </div>
      <button className="wide" type="submit" disabled={use.busy || !code.trim()}>
        Sign in with the code
      </button>
      <ErrorText error={use.error} />
    </form>
  );
}
