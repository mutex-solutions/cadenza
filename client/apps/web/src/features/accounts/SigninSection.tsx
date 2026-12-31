import { useState } from "react";
import { methodsLabel, signupLabel, signupReason } from "@cadenza/app-state/web";
import type { SigninSettings } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useAdminStatus } from "./useAdminStatus.ts";
import { useAdminVersion } from "./useAdminVersion.ts";
import { SigninMethodsPanel } from "../signin/index.ts";

/** Why sign-up is as it is; nothing until the server said what CADENZA_SIGNUP is. */
function SignupReason({ signup, settings }: { signup: string; settings: SigninSettings | undefined }) {
  const { status } = useAdminStatus(signup);
  const reason = status && signupReason(signup, status.signup, settings);
  return reason ? <small>{reason}</small> : null;
}

/**
 * Admin → Sign-up and sign-in: who may make an account (set on the server,
 * read-only here) and the ways in, which admins switch on and off.
 */
export function SigninSection() {
  const { version, error, reload } = useAdminVersion();
  const [settings, setSettings] = useState<SigninSettings>();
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
                      <span className="set-wrap">Only you</span>
                      <small>
                        To add other people, switch it to Public under <Link to="/admin/server">Server</Link>, then invite them.
                      </small>
                    </>
                  ) : (
                    <>
                      <span className="set-wrap">{signupLabel(version.signup, settings?.sso, version.signin_methods)}</span>
                      <SignupReason signup={version.signup} settings={settings} />
                    </>
                  )}
                </span>
              </li>
            )}
            {version.signin_methods && (
              <li className="set-cell">
                <span className="set-tx">
                  <span className="set-wrap">Allowed sign-in methods</span>
                  <small>{methodsLabel(version.signin_methods)}</small>
                </span>
              </li>
            )}
          </ul>
        </section>
      )}
      <SigninMethodsPanel methods={version?.signin_methods} onChanged={reload} onSettings={setSettings} />
    </>
  );
}
