import { useLayoutEffect, useRef, useState, type FormEvent } from "react";
import { issuerProblem, needsFreshSignIn, parseDomains, signInAgain } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { SigninSettings, SSOSettings, SSOSettingsChange } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, Dialog, ErrorText, SwitchRow, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { changeSigninSettings } from "./changeSigninSettings.ts";
import "./signin.css";

const T = S.companySignin;

interface Props {
  settings: SigninSettings;
  onSaved: (s: SigninSettings) => void;
  onClose: () => void;
  /** Where Test sign-in sends the browser; tests pass a fake. */
  go?: (url: string) => void;
}

const issuer = (s = "") => s.trim().replace(/\/+$/, "");

/** What the form shows of the settings it was opened with. */
const formOf = (sso?: SSOSettings) => ({
  name: sso?.name || "",
  issuer: sso?.issuer || "",
  client: sso?.client_id || "",
  secret: "",
  domains: (sso?.domains ?? []).join(", "),
  admins: sso?.admin_group || "",
  only: !!sso?.only,
});

/**
 * Only what differs from the settings the form was opened with, so that it undoes nobody else's change. The client ID and
 * the secret go with the issuer they were typed for, and another issuer goes with its client ID.
 */
function edited(was: SSOSettings | undefined, f: ReturnType<typeof formOf>): SSOSettingsChange {
  const old = formOf(was);
  const change: SSOSettingsChange = {};
  const moved = issuer(f.issuer) !== issuer(old.issuer);
  const newClient = f.client.trim() !== old.client.trim();
  if (!was?.on) change.on = true;
  if (f.name.trim() !== old.name.trim()) change.name = f.name.trim();
  if (moved || newClient || f.secret) change.issuer = issuer(f.issuer);
  if (moved || newClient) change.client_id = f.client.trim();
  if (f.secret) change.client_secret = f.secret;
  if (parseDomains(f.domains).join() !== parseDomains(old.domains).join()) change.domains = parseDomains(f.domains);
  if (f.admins.trim() !== old.admins.trim()) change.admin_group = f.admins.trim();
  if (f.only !== old.only) change.only = f.only;
  return change;
}

/** Company SSO through OpenID Connect: provider, who may join, admins, SSO only. */
export function SSOSheet({ settings, onSaved, onClose, go = (u) => location.assign(u) }: Props) {
  const { client } = useServices();
  const cur = settings.sso;
  const [f, setF] = useState(() => formOf(cur));
  const [problem, setProblem] = useState<string>();
  const [stale, setStale] = useState(false);
  const [presses, setPresses] = useState(0);
  const set = (k: keyof typeof f) => (v: string) => setF({ ...f, [k]: v });
  const save = useAction(async () => {
    onSaved(await changeSigninSettings(client, { sso_change: edited(cur, f) }));
  });
  const actions = useRef<HTMLDivElement>(null);
  const stood = useRef<number>(undefined);
  /** Remembers where the buttons stand, right before what the test says comes or goes above them. */
  const hold = () => (stood.current = actions.current?.getBoundingClientRect().top);
  const test = useAction(async () => {
    hold();
    setStale(false);
    try {
      go((await client.call("sso-start", { body: { return: "/settings" } })).url);
    } catch (e) {
      hold();
      // With SSO only on, signing out is for good for everyone but the owner: the server says who can come back, and an
      // older one doesn't.
      setStale(needsFreshSignIn(e) && (!cur?.only || (e instanceof ApiError && e.reason === "sso_sign_in_again")));
      throw e;
    }
  });
  // The sheet scrolls by what came or went: the button just pressed stays under the pointer. Safari scrolls by whole pixels
  // and drops the fraction: once that is most of a pixel, one more makes up for it.
  useLayoutEffect(() => {
    const row = actions.current;
    const sheet = row?.closest(".dlg-b");
    const before = stood.current;
    if (!row || !sheet || before === undefined) return;
    const moved = () => row.getBoundingClientRect().top - before;
    const distance = moved();
    sheet.scrollTop += distance;
    // At exactly half a pixel, removing the message must undo the rounding that added it.
    const left = moved();
    sheet.scrollTop += distance < 0 ? -Math.round(-left) : Math.round(left);
  }, [stale, test.error, test.busy]);
  const google = issuer(f.issuer) === "https://accounts.google.com";
  const newIssuer = !!cur?.issuer && issuer(f.issuer) !== issuer(cur.issuer);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const p = issuerProblem(f.issuer);
    setProblem(p);
    setPresses((n) => n + 1);
    if (!p) void save.run();
  };
  return (
    <Dialog title="Company SSO" onClose={onClose}>
      <form className="form" onSubmit={submit}>
        <p className="dlg-hint">
          OpenID Connect: works with Keycloak, Authentik, Okta, Entra ID and Google Workspace. Redirect URI:{" "}
          <span className="mono set-wrap">{settings.redirect_uri}</span>
        </p>
        <TextField
          id="sso-name"
          label="Name on the button"
          autoComplete="off"
          value={f.name}
          onChange={(e) => set("name")(e.target.value)}
          placeholder="Acme SSO"
        />
        <TextField
          id="sso-iss"
          label="Issuer URL"
          autoComplete="off"
          value={f.issuer}
          onChange={(e) => set("issuer")(e.target.value)}
          placeholder="https://id.acme.dev/realms/acme"
          hint="From your provider's OpenID settings; it starts with https://"
          aria-invalid={problem ? true : undefined}
        />
        {/* A new one for each press, so the same problem comes into view again. */}
        <ErrorText key={presses} error={problem} />
        <TextField id="sso-cid" label="Client ID" autoComplete="off" value={f.client} onChange={(e) => set("client")(e.target.value)} />
        <TextField
          id="sso-sec"
          label="Client secret"
          type="password"
          autoComplete="off"
          value={f.secret}
          onChange={(e) => set("secret")(e.target.value)}
          placeholder={cur?.on && !newIssuer ? "Saved. Type to replace it" : ""}
          hint={newIssuer ? "Another issuer needs its own secret. Type it again even if it is the same." : undefined}
        />
        <TextField
          id="sso-dom"
          label={google ? T.googleDomainsLabel : T.domainsLabel}
          autoComplete="off"
          value={f.domains}
          onChange={(e) => set("domains")(e.target.value)}
          placeholder="acme.dev"
          hint={google ? T.googleDomains : "Separate with commas. Leave empty to allow anyone your provider signs in."}
        />
        <TextField
          id="sso-adm"
          label="Admin group"
          autoComplete="off"
          value={f.admins}
          onChange={(e) => set("admins")(e.target.value)}
          placeholder="cadenza-admins"
          hint="Members of this group in your provider are admins here."
        />
        <div className="cell-g">
          <SwitchRow
            label="SSO only"
            hint="Everyone but the owner signs in through SSO. Their passkeys, email codes and passwords stop working."
            on={f.only}
            onToggle={() => setF({ ...f, only: !f.only })}
          />
        </div>
        <p className="dlg-hint">{T.staysOn}</p>
        <ErrorText error={save.error ?? (stale ? null : test.error)} />
        {stale && (
          <div className="sso-again" role="alert">
            <p>{T.testAgain}</p>
            <Button variant="link" onClick={() => void signInAgain(client, go, "/admin/signin")}>
              {T.signInAgain}
            </Button>
          </div>
        )}
        <div className="dlg-actions" ref={actions}>
          <Button onClick={onClose}>Cancel</Button>
          <Button onClick={() => void test.run()} disabled={!cur?.on} busy={test.busy}>
            Test sign-in
          </Button>
          <Button variant="pri" type="submit" busy={save.busy}>
            Save
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
