/*
 * The question asked before a signed-in browser hands its sign-in to an app:
 * any page can link here with an app's challenge, so the person confirms
 * that they started signing in from the Cadenza app on this device.
 */
import { appRequest } from "@cadenza/app-state";
import { ErrorText, Logo, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { handOffToApp } from "./webauthn.ts";

/**
 * The origin of a web app on another origin that asked for this sign-in (a
 * web app with several servers), or "" for the phone app and this server's
 * own App Link.
 */
function webAppOrigin(redirect: string, host: string): string {
  try {
    const u = new URL(redirect);
    if ((u.protocol !== "https:" && u.protocol !== "http:") || u.host === host) return "";
    return u.origin;
  } catch {
    return "";
  }
}

/** Asks before signing the Cadenza app in with this browser's sign-in. */
export function AppConsent({ onCancel, go }: { onCancel: () => void; go: (url: string) => void }) {
  const { client } = useServices();
  const host = location.host;
  const redirect = appRequest(location.search)?.redirect ?? "";
  const web = webAppOrigin(redirect, location.host);
  const allow = useAction(async () => {
    await handOffToApp(client, location.search, go);
  });
  return (
    <div className="auth card">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      {web ? (
        <>
          <h1>Use this server from {web}?</h1>
          <p>
            Sign in to use <strong>{host}</strong> from <strong>{web}</strong> as you. That web app can then read and answer everything you
            can.
          </p>
          <p className="muted">
            Continue only if you just added this server in the Cadenza web app at {web}. If you followed a link, cancel.
          </p>
        </>
      ) : (
        <>
          <h1>Sign in the app?</h1>
          <p>
            Sign in <strong>{redirect.startsWith("cadenza:") ? "the Cadenza app on this device" : redirect.split("?")[0]}</strong> to{" "}
            <strong>{host}</strong> as you. It can then read and answer everything you can.
          </p>
          <p className="muted">Continue only if you just chose Sign in in the Cadenza app. If you followed a link, cancel.</p>
        </>
      )}
      <ErrorText error={allow.error} />
      <button className="primary" disabled={allow.busy} onClick={() => void allow.run()} style={{ width: "100%" }}>
        Sign in the app
      </button>
      <button onClick={onCancel} style={{ width: "100%", marginTop: "0.5rem" }}>
        Cancel
      </button>
    </div>
  );
}
