import { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { appRequest } from "@cadenza/app-state";
import { ApiError, type Output } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import { AppConsent, EmailLinkPage, Login, PasskeyBanner, SigninPage, VerifyEmailPage } from "../features/signin/index.ts";
import { KeyProvider } from "./keys.tsx";
import { matchRoute } from "./registry.ts";
import { usePath } from "./router.tsx";
import { ROUTES } from "./routes.ts";
import { useServices } from "./services.tsx";
import { SessionProvider } from "./session.tsx";
import { Shell } from "./shell/Shell.tsx";

type Auth = "checking" | "setup" | "login" | "app" | "in" | "error";
const SIGNED_IN = "cadenza.signedIn";

function remember(on: boolean) {
  try {
    if (on) localStorage.setItem(SIGNED_IN, "1");
    else localStorage.removeItem(SIGNED_IN);
  } catch {
    /* private mode */
  }
}

function remembered(): boolean {
  try {
    return localStorage.getItem(SIGNED_IN) === "1";
  } catch {
    return false;
  }
}

export function App() {
  const path = usePath();
  if (path === "/account/verify-email") {
    return (
      <main id="main" className="legacy">
        <VerifyEmailPage />
      </main>
    );
  }
  const match = matchRoute(ROUTES, path);
  if (match?.route.public) {
    const Screen = match.route.component;
    return (
      <main id="main" className="legacy">
        <Suspense fallback={<p className="muted lib-msg">{S.app.loading}</p>}>
          <Screen params={match.params} />
        </Suspense>
      </main>
    );
  }
  return <SignedIn />;
}

/** Everything behind sign-in: first run, log in, then the app. */
function SignedIn() {
  const services = useServices();
  const { client, sync } = services;
  const [auth, setAuth] = useState<Auth>("checking");
  const [error, setError] = useState<unknown>(null);
  const [legal, setLegal] = useState<Output<"version">["legal"]>();

  const check = useCallback(async () => {
    setAuth("checking");
    try {
      const v = await client.call("version");
      setLegal(v.legal);
      if (v.setup_needed) return setAuth("setup");
      await client.call("me");
      remember(true);
      // An app opened this sign-in in a browser that is signed in already:
      // ask first, since any link can carry an app's challenge.
      if (location.pathname.startsWith("/signin") && appRequest(location.search)) return setAuth("app");
      if (location.pathname.startsWith("/signin")) history.replaceState(null, "", "/");
      setAuth("in");
    } catch (e) {
      if (e instanceof ApiError && e.unauthorized) {
        remember(false);
        setAuth("login");
      } else if (e instanceof ApiError && e.offline && remembered()) {
        setAuth("in"); // offline: show the saved copy
      } else {
        setError(e);
        setAuth("error");
      }
    }
  }, [client]);

  useEffect(() => {
    services.unauthorized.handler = () => {
      remember(false);
      services.library.reset();
      void sync.clear();
      setAuth("login");
    };
    void check();
  }, [check, services, sync]);

  useEffect(() => {
    if (auth !== "in") return;
    void sync.start();
    const online = () => sync.reconnect();
    window.addEventListener("online", online);
    return () => {
      window.removeEventListener("online", online);
      sync.stop();
    };
  }, [auth, sync]);

  const signedIn = useCallback(() => {
    remember(true);
    if (location.pathname.startsWith("/signin")) history.replaceState(null, "", "/");
    setAuth("in");
  }, []);

  const session = useMemo(
    () => ({
      logout: async () => {
        try {
          await client.call("logout");
        } catch {
          // Signed out here either way; the server forgets the session when it expires.
        }
        remember(false);
        services.library.reset();
        await sync.clear();
        setAuth("login");
      },
    }),
    [client, services, sync],
  );

  switch (auth) {
    case "checking":
      return <p className="muted lib-msg">{S.app.loading}</p>;
    case "setup":
      return (
        <div className="legacy">
          <Login setup legal={legal} onDone={signedIn} />
        </div>
      );
    case "app":
      return (
        <div className="legacy">
          <AppConsent
            go={(u) => location.assign(u)}
            onCancel={() => {
              history.replaceState(null, "", "/");
              setAuth("in");
            }}
          />
        </div>
      );
    case "login":
      return (
        <div className="legacy">
          {location.pathname === "/signin/email" ? <EmailLinkPage onDone={signedIn} /> : <SigninPage onDone={signedIn} />}
        </div>
      );
    case "error":
      return (
        <div className="legacy auth card">
          <h1>Can't open Cadenza</h1>
          <ErrorText error={error} />
          <button onClick={() => void check()}>Try again</button>
        </div>
      );
    case "in":
      return (
        <SessionProvider value={session}>
          <KeyProvider>
            <PasskeyBanner />
            <Shell />
          </KeyProvider>
        </SessionProvider>
      );
  }
}
