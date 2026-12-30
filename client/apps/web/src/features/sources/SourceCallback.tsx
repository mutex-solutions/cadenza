import { PlainError } from "@cadenza/app-transport";
import { useEffect, useRef, useState } from "react";
import { AuthPage, Button, ErrorText } from "@cadenza/ui-web";
import { navigate } from "../../app/router.tsx";
import { sourceNames } from "./sourceNames.ts";
import { useServices } from "../../app/services.tsx";
import { applyAlso, takeAlso } from "./also.ts";
import { finishSignIn } from "./finish.ts";
import "./registry.ts";

/** The name this browser gets in the other server's list of devices. */
function deviceName(): string {
  return `Cadenza web at ${location.host}`;
}

/**
 * Redeem only once even if React replays the effect. Never retain the code in history. What adding the source also
 * asked for (settings sync, public links) is done next, with the sign-in just made.
 */
export default function SourceCallback() {
  const { sources, client, toaster } = useServices();
  const [error, setError] = useState<unknown>(null);
  const [href] = useState(() => location.href);
  const once = useRef<Promise<string> | null>(null);
  useEffect(() => {
    let active = true;
    history.replaceState(null, "", location.pathname);
    // Only for the home account signed in now (this page shows only once that is known).
    once.current ??= client
      .call("me")
      .then((me) => finishSignIn(sources.full, href, deviceName(), me.owner_id))
      .then(async (id) => {
        const also = takeAlso(id);
        const sc = sources.scope(id);
        if (!sc || (!also.sync && !also.publish)) return "/";
        const { syncThrough } = await import("../../app/settingsSync.ts");
        return applyAlso(also, {
          home: client,
          source: { name: sourceNames(sources.getState()).name(id) ?? sc.source.name, url: sc.source.url, client: sc.client },
          say: (m) => toaster.show(m),
          syncThrough: (url) => syncThrough(url, true),
        });
      });
    once.current.then(
      (to) => active && navigate(to, { replace: true }),
      () => active && setError(new PlainError("Try signing in to the server again from Settings → Sources.")),
    );
    return () => {
      active = false;
    };
  }, [sources, client, toaster, href]);
  return (
    <AuthPage title={error ? "Couldn't sign in" : "Signing in…"}>
      <ErrorText error={error} />
      {error ? <Button onClick={() => navigate("/", { replace: true })}>Back to the library</Button> : null}
    </AuthPage>
  );
}
