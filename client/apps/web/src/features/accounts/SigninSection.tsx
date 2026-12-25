import { methodsLabel, signupLabel } from "@cadenza/app-state/web";
import { ErrorText } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useAdminVersion } from "./useAdminVersion.ts";
import { SigninMethodsPanel } from "../signin/index.ts";

/**
 * Admin → Sign-up and sign-in: who may make an account (set on the server,
 * read-only here) and the ways in, which admins switch on and off.
 */
export function SigninSection() {
  const { version, error, reload } = useAdminVersion();
  return (
    <>
      <ErrorText error={error} onRetry={reload} />
      {(version?.signup || version?.signin_methods) && (
        <section className="set-section" aria-labelledby="signup-title">
          <h2 id="signup-title" className="set-lbl">
            {version.signup ? "Sign-up" : "Allowed methods"}
          </h2>
          <ul className="set-cells">
            {version.signup && (
              <li className="set-cell">
                <span className="set-tx">
                  {version.mode === "local" ? (
                    <>
                      <span className="set-ink">Only you: this server is in Local mode</span>
                      <small>
                        To add other people, switch it to Public under <Link to="/admin/server">Server</Link>, then invite them.
                      </small>
                    </>
                  ) : (
                    <>
                      <span className="set-ink">{signupLabel(version.signup)}</span>
                      <small>Set by CADENZA_SIGNUP on the server.</small>
                    </>
                  )}
                </span>
              </li>
            )}
            {version.signin_methods && (
              <li className="set-cell">
                <span className="set-tx">
                  <span className="set-ink">Allowed sign-in methods</span>
                  <small>{methodsLabel(version.signin_methods)}</small>
                </span>
              </li>
            )}
          </ul>
        </section>
      )}
      <SigninMethodsPanel onChanged={reload} />
    </>
  );
}
