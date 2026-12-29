import { useState } from "react";
import { signInAgain } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { CompanyAccount as Company } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const T = S.companySignin;

/** Settings → Account → Company account: whether it is connected, and Connect, which goes to the company's sign-in and comes back. */
export function CompanyAccount({ company, go }: { company: Company; go: (url: string) => void }) {
  const { client } = useServices();
  const [stale, setStale] = useState(false);
  const connect = useAction(async () => {
    setStale(false);
    try {
      go((await client.call("sso-start", { body: { return: location.pathname } })).url);
    } catch (e) {
      // Only when signing in again helps: with SSO only on, signing out could be for good.
      setStale(e instanceof ApiError && e.reason === "sso_sign_in_again");
      throw e;
    }
  });
  return (
    <section className="set-section" aria-labelledby="company-title">
      <h2 id="company-title" className="set-lbl">
        {T.title}
      </h2>
      <ul className="set-cells">
        <li className="set-cell">
          <span className="set-tx">
            <span className="set-ink set-wrap">{company.name}</span>
            <small>{company.connected ? T.connected : T.use}</small>
          </span>
          {!company.connected && (
            <button
              type="button"
              className="set-link"
              aria-label={T.connectName(company.name)}
              onClick={() => void connect.run()}
              disabled={connect.busy}
            >
              {T.connect}
            </button>
          )}
        </li>
      </ul>
      {stale ? (
        <p className="set-note" role="alert">
          {T.stale}{" "}
          <Button variant="link" onClick={() => void signInAgain(client, go, location.pathname)}>
            {T.signInAgain}
          </Button>
        </p>
      ) : (
        <ErrorText error={connect.error} />
      )}
    </section>
  );
}
