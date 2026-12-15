import { useState, type FormEvent } from "react";
import { issuerProblem, parseDomains } from "@cadenza/app-state";
import type { SigninSettings } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { Field } from "./Field.tsx";
import { Switch } from "./Switch.tsx";

interface Props {
  settings: SigninSettings;
  onSaved: (s: SigninSettings) => void;
  onClose: () => void;
  /** Where Test sign-in sends the browser; tests pass a fake. */
  go?: (url: string) => void;
}

/** Company SSO through OpenID Connect: provider, who may join, admins, SSO only. */
export function SSOSheet({ settings, onSaved, onClose, go = (u) => location.assign(u) }: Props) {
  const { client } = useServices();
  const cur = settings.sso;
  const [f, setF] = useState({
    name: cur?.name || "",
    issuer: cur?.issuer || "",
    client: cur?.client_id || "",
    secret: "",
    domains: (cur?.domains ?? []).join(", "),
    admins: cur?.admin_group || "",
    only: !!cur?.only,
  });
  const [problem, setProblem] = useState<string>();
  const set = (k: keyof typeof f) => (v: string) => setF({ ...f, [k]: v });
  const save = useAction(async () => {
    const sso = {
      on: true,
      name: f.name,
      issuer: f.issuer.trim(),
      client_id: f.client.trim(),
      client_secret: f.secret || undefined,
      domains: parseDomains(f.domains),
      group: cur?.group,
      admin_group: f.admins.trim(),
      only: f.only,
    };
    onSaved(await client.call("signin-settings-set", { body: { ...settings, sso } }));
  });
  const test = useAction(async () => go((await client.call("sso-start", { body: { return: "/settings" } })).url));
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const p = issuerProblem(f.issuer);
    setProblem(p);
    if (!p) void save.run();
  };
  return (
    <div className="sheet" role="dialog" aria-modal="true" aria-labelledby="sso-title">
      <form className="sheet-body" onSubmit={submit}>
        <h2 id="sso-title">Company SSO</h2>
        <p className="small muted">
          OpenID Connect: works with Keycloak, Authentik, Okta, Entra ID and Google Workspace. Redirect URI:{" "}
          <span className="mono">{settings.redirect_uri}</span>
        </p>
        <Field id="sso-name" label="Name on the button" value={f.name} onChange={set("name")} placeholder="Acme SSO" />
        <Field id="sso-iss" label="Issuer URL" value={f.issuer} onChange={set("issuer")} placeholder="https://id.acme.dev/realms/acme" />
        {problem && (
          <p className="error" role="alert">
            {problem}
          </p>
        )}
        <Field id="sso-cid" label="Client ID" value={f.client} onChange={set("client")} />
        <Field
          id="sso-sec"
          label="Client secret"
          type="password"
          value={f.secret}
          onChange={set("secret")}
          placeholder={cur?.on ? "Saved. Type to replace it" : ""}
        />
        <Field id="sso-dom" label="Who may join (email domains)" value={f.domains} onChange={set("domains")} placeholder="acme.dev" />
        <Field id="sso-adm" label="Admin group" value={f.admins} onChange={set("admins")} placeholder="cadenza-admins" />
        <Switch
          label="SSO only"
          hint="Turns off passkeys without SSO, email links and passwords for everyone but you."
          on={f.only}
          onChange={(only) => setF({ ...f, only })}
        />
        <ErrorText error={save.error ?? test.error} />
        <div className="row">
          <button type="button" onClick={onClose}>
            Cancel
          </button>
          <span className="spacer" />
          <button type="button" onClick={() => void test.run()} disabled={!cur?.on || test.busy}>
            Test sign-in
          </button>
          <button className="primary" type="submit" disabled={save.busy}>
            Save
          </button>
        </div>
      </form>
    </div>
  );
}
