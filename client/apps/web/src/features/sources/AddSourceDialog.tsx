import { useState, type FormEvent } from "react";
import { checkServerUrl, connectionLine, sourceId } from "@cadenza/app-state";
import { Button, Dialog, SwitchRow, TextField, useOpeningClick } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { rememberAlso } from "./also.ts";
import { sourceNames } from "./sourceNames.ts";
import { useSources } from "./useSources.ts";
import { modeName } from "./wording.ts";
import "./registry.ts";

/**
 * Add server: another Cadenza server's address, what else to use it for (settings sync, and public links when it
 * is a Public source), then its sign-in in this tab.
 */
export function AddSourceDialog() {
  const { sources, toaster } = useServices();
  const st = useSources();
  const { adding, addingUrl, homeMode } = st;
  const homeName = sourceNames(st).name("") ?? st.homeName;
  const [url, setUrl] = useState(addingUrl);
  const [error, setError] = useState("");
  const [checking, setChecking] = useState(false);
  const [found, setFound] = useState<{ host: string; mode: string }>();
  const [sync, setSync] = useState(false);
  const [publish, setPublish] = useState(false);
  useOpeningClick(!!found); // Continue becomes Add and sign in
  if (!adding) return null;
  const back = () => {
    setFound(undefined);
    setSync(false);
    setPublish(false);
  };
  const close = () => {
    setUrl("");
    setError("");
    back();
    sources.setAdding(false);
  };
  const check = async (e: FormEvent) => {
    e.preventDefault();
    setChecking(true);
    const r = await sources.full.check(url);
    setChecking(false);
    if ("error" in r) return setError(r.error);
    const checked = checkServerUrl(url);
    setFound({ host: checked.ok ? sourceId(checked.url) : url.trim(), mode: r.mode });
  };
  const add = (e: FormEvent) => {
    e.preventDefault();
    const r = sources.full.add(url);
    if (!r.ok) {
      back();
      return setError(r.error);
    }
    rememberAlso(r.source.id, { sync, publish });
    close();
    toaster.show(`Added ${r.source.name}`);
    void sources.full.signIn(r.source.id);
  };
  if (found)
    return (
      <Dialog title="Add server" onClose={close} className="src-dlg">
        <form onSubmit={add} className="src-add-form">
          <p className="muted">
            {found.host} is a {modeName(found.mode) || "Cadenza"} source. You sign in there next. You can also use it for:
          </p>
          <div className="cell-g">
            <SwitchRow
              label="Settings sync"
              hint={`Keep this browser's settings on ${found.host}, so your other phones and browsers that sync through it match. Sign-ins never sync.`}
              on={sync}
              onToggle={() => setSync(!sync)}
            />
            {found.mode === "public" && homeMode !== "public" && (
              <SwitchRow label="Publish there" hint={connectionLine(homeName)} on={publish} onToggle={() => setPublish(!publish)} />
            )}
          </div>
          <Button type="submit" variant="pri" block>
            Add and sign in
          </Button>
          <Button variant="link" onClick={back}>
            Change the address
          </Button>
        </form>
      </Dialog>
    );
  if (sources.full.noSignIn)
    return (
      <Dialog title="Add server" onClose={close} className="src-dlg">
        <p role="alert">{sources.full.noSignIn}</p>
        <Button variant="pri" block onClick={close}>
          OK
        </Button>
      </Dialog>
    );
  return (
    <Dialog title="Add server" onClose={close} className="src-dlg">
      <form onSubmit={(e) => void check(e)} className="src-add-form">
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
          {checking ? "Checking…" : "Continue"}
        </Button>
      </form>
    </Dialog>
  );
}
