import { useState, type FormEvent } from "react";
import { Button, Dialog, TextField } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useSources } from "./useSources.ts";

/**
 * Add a source (the mock's sheet): another Cadenza server's address, then
 * its sign-in in this tab. Servers never see each other.
 */
export function AddSourceDialog() {
  const { sources, toaster } = useServices();
  const { adding } = useSources();
  const [url, setUrl] = useState("");
  const [error, setError] = useState("");
  if (!adding) return null;
  const close = () => {
    setUrl("");
    setError("");
    sources.setAdding(false);
  };
  const add = (e: FormEvent) => {
    e.preventDefault();
    const r = sources.add(url);
    if (!r.ok) return setError(r.error);
    close();
    toaster.show(`Added ${r.source.name}`);
    void sources.signIn(r.source.id);
  };
  return (
    <Dialog title="Add a server" onClose={close} className="src-dlg">
      <form onSubmit={add} className="src-add-form">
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
        <Button type="submit" variant="pri" block disabled={!url.trim()}>
          Add and sign in
        </Button>
      </form>
    </Dialog>
  );
}
