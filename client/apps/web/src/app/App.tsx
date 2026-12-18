import { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { appRequest } from "@cadenza/app-state";
import { ApiError, type Output } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import { AppConsent, EmailLinkPage, Login, OwnerSetup, PasskeyBanner, SigninPage, VerifyEmailPage } from "../features/signin/index.ts";
import { KeyProvider } from "./keys.tsx";
import { matchRoute } from "./registry.ts";
import { usePath } from "./router.tsx";
import { ROUTES } from "./routes.ts";
import { useServices } from "./services.tsx";
import { SessionProvider } from "./session.tsx";
import { Shell, ShellErrorBoundary } from "./shell/Shell.tsx";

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

/** Drops the offline shell from this page, even when the API is on another origin or logout failed. */
function clearPrivateCaches(): void {
  try {
    if ("serviceWorker" in navigator) navigator.serviceWorker?.controller?.postMessage({ type: "clear-private-caches" });
  } catch {
    /* no service worker in this browser */
  }
  try {
    if (typeof caches !== "undefined" && typeof caches.keys === "function") {
      void caches
        .keys()
        .then((keys) => Promise.all(keys.filter((k) => k.startsWith("cadenza-")).map((k) => caches.delete(k))))
        .catch(() => undefined);
    }
  } catch {
    /* Cache Storage unavailable, e.g. an insecure context */
  }
}

export function App() {
  const path = usePath();
  if (path === "/account/verify-email") {
    return (
      <ShellErrorBoundary resetKey={path}>
        <main id="main" className="legacy">
          <VerifyEmailPage />
        </main>
      </ShellErrorBoundary>
    );
  }
  const match = matchRoute(ROUTES, path);
  if (match?.route.public) {
    const Screen = match.route.component;
    return (
      <ShellErrorBoundary resetKey={path}>
        <main id="main" className="legacy">
          <Suspense fallback={<p className="muted lib-msg">{S.app.loading}</p>}>
            <Screen params={match.params} />
          </Suspense>
        </main>
      </ShellErrorBoundary>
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
  const [setupByEmail, setSetupByEmail] = useState(false);

  const resetSession = useCallback(async () => {
    remember(false);
    clearPrivateCaches();
    services.library.stop();
    await sync.clear();
    setAuth("login");
  }, [services, sync]);

  const check = useCallback(async () => {
    setAuth("checking");
    try {
      const v = await client.call("version");
      setLegal(v.legal);
      setSetupByEmail(v.setup_by_email ?? false);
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
        await resetSession();
      } else if (e instanceof ApiError && e.offline && remembered()) {
        setAuth("in"); // offline: show the saved copy
      } else {
        setError(e);
        setAuth("error");
      }
    }
  }, [client, resetSession]);

  useEffect(() => {
    services.unauthorized.handler = () => {
      void resetSession();
    };
    void check();
  }, [check, resetSession, services]);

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
        await resetSession();
      },
    }),
    [client, resetSession],
  );

  switch (auth) {
    case "checking":
      return <p className="muted lib-msg">{S.app.loading}</p>;
    case "setup":
      return (
        <div className="legacy">
          {setupByEmail ? <OwnerSetup legal={legal} onDone={signedIn} /> : <Login setup legal={legal} onDone={signedIn} />}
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
