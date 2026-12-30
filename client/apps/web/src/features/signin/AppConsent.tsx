/*
 * The question asked before a signed-in browser hands its sign-in to an app:
 * any page can link here with an app's challenge, so the person confirms
 * that they started signing in from the Cadenza app on this device.
 */
import { appRequest } from "@cadenza/app-state/web";
import { AuthPage, Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { handOffToApp } from "./webauthn.ts";

/**
 * The origin of a web app that asked for this sign-in, or "" for the phone app and this server's own App Link. A web
 * app may stand on this very host, with another scheme or as a copy to try out.
 */
function webAppOrigin(redirect: string): string {
  try {
    const u = new URL(redirect);
    if (u.protocol !== "https:" && u.protocol !== "http:") return "";
    if (u.origin === location.origin && u.pathname === "/app/signin") return "";
    return u.origin;
  } catch {
    return "";
  }
}

export function AppConsent({ onCancel, go }: { onCancel: () => void; go: (url: string) => void }) {
  const { client } = useServices();
  const host = location.host;
  const redirect = appRequest(location.search)?.redirect ?? "";
  const web = webAppOrigin(redirect);
  const target = redirect.startsWith("cadenza:")
    ? "the Cadenza app on this device"
    : redirect.startsWith("cadenza-dev:")
      ? "the Cadenza Dev app on this device"
      : redirect.split("?")[0];
  const allow = useAction(async () => {
    await handOffToApp(client, location.search, go);
  });
  return (
    <AuthPage title={web ? `Use this server from ${web}?` : "Sign in the app?"} where="">
      {web ? (
        <>
          <p className="auth-lede">
            Sign in to use <strong>{host}</strong> from <strong>{web}</strong> as you. That web app can then read and answer everything you
            can.
          </p>
          <p className="auth-lede">
            Continue only if you just added this server in the Cadenza web app at {web}. If you followed a link, cancel.
          </p>
        </>
      ) : (
        <>
          <p className="auth-lede">
            Sign in <strong>{target}</strong> to <strong>{host}</strong> as you. It can then read and answer everything you can.
          </p>
          <p className="auth-lede">Continue only if you just chose Sign in in the Cadenza app. If you followed a link, cancel.</p>
        </>
      )}
      <ErrorText error={allow.error} />
      <Button variant="pri" block busy={allow.busy} onClick={() => void allow.run()}>
        Sign in the app
      </Button>
      <Button block onClick={onCancel}>
        Cancel
      </Button>
    </AuthPage>
  );
}
