import { useState, type FormEvent } from "react";
import { Button, Dialog, TextField } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useSources } from "./useSources.ts";

/** Add a source: another Cadenza server's address, then its sign-in in this tab. Servers never see each other. */
export function AddSourceDialog() {
  const { sources, toaster } = useServices();
  const { adding } = useSources();
  const [url, setUrl] = useState("");
  const [error, setError] = useState("");
  const [checking, setChecking] = useState(false);
  if (!adding) return null;
  const close = () => {
    setUrl("");
    setError("");
    sources.setAdding(false);
  };
  const add = async (e: FormEvent) => {
    e.preventDefault();
    setChecking(true);
    const problem = await sources.check(url);
    setChecking(false);
    if (problem) return setError(problem);
    const r = sources.add(url);
    if (!r.ok) return setError(r.error);
    close();
    toaster.show(`Added ${r.source.name}`);
    void sources.signIn(r.source.id);
  };
  return (
    <Dialog title="Add a source" onClose={close} className="src-dlg">
      <form onSubmit={(e) => void add(e)} className="src-add-form">
        <p className="muted">
          Another Cadenza server, like your company's. Type its address, then sign in there. Servers never see each other.
        </p>
        <TextField
          label="Address"
          error={error}
          placeholder="cadenza.example.com"
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          inputMode="url"
          value={url}
          onChange={(e) => {
            setUrl(e.target.value);
            setError("");
          }}
        />
        <Button type="submit" variant="pri" block disabled={!url.trim() || checking}>
          {checking ? "Checking…" : "Add and sign in"}
        </Button>
      </form>
    </Dialog>
  );
}
