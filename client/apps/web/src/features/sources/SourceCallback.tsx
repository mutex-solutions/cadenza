import { useEffect, useRef, useState } from "react";
import { AuthPage, Button, ErrorText } from "@cadenza/ui-web";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { finishSignIn } from "./finish.ts";

/** The name this browser gets in the other server's list of devices. */
function deviceName(): string {
  return `Cadenza web at ${location.host}`;
}

/** Redeem only once even if React replays the effect. Never retain the code in history. */
export default function SourceCallback() {
  const { sources, client } = useServices();
  const [error, setError] = useState<unknown>(null);
  const [href] = useState(() => location.href);
  const once = useRef<Promise<string> | null>(null);
  useEffect(() => {
    let active = true;
    history.replaceState(null, "", location.pathname);
    // Only for the home account signed in now (this page shows only once that is known).
    once.current ??= client.call("me").then((me) => finishSignIn(sources, href, deviceName(), me.owner_id));
    once.current.then(
      () => active && navigate("/", { replace: true }),
      () => active && setError(new Error("Try signing in to the server again from Settings → Sources.")),
    );
    return () => {
      active = false;
    };
  }, [sources, client, href]);
  return (
    <AuthPage title={error ? "Couldn't sign in" : "Signing in…"}>
      <ErrorText error={error} />
      {error ? <Button onClick={() => navigate("/", { replace: true })}>Back to the library</Button> : null}
    </AuthPage>
  );
}
