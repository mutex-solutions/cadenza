import { lazy, Suspense, useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { appRequest } from "@cadenza/app-state";
import { ApiError, type Output } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { AuthPage, Button, ErrorText } from "@cadenza/ui-web";

// The signed-out screens load on use: a signed-in visit never downloads them (bundle budget).
const signin = () => import("../features/signin/index.ts");
const AppConsent = lazy(() => signin().then((m) => ({ default: m.AppConsent })));
const EmailLinkPage = lazy(() => signin().then((m) => ({ default: m.EmailLinkPage })));
const Login = lazy(() => signin().then((m) => ({ default: m.Login })));
const OwnerSetup = lazy(() => signin().then((m) => ({ default: m.OwnerSetup })));
const PasskeyBanner = lazy(() => signin().then((m) => ({ default: m.PasskeyBanner })));
const SigninPage = lazy(() => signin().then((m) => ({ default: m.SigninPage })));
const VerifyEmailPage = lazy(() => signin().then((m) => ({ default: m.VerifyEmailPage })));

/** Waits quietly for a lazy screen: the page background, no flash of text. */
function Lazy({ children }: { children: ReactNode }) {
  return <Suspense fallback={null}>{children}</Suspense>;
}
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
        <Lazy>
          <VerifyEmailPage />
        </Lazy>
      </ShellErrorBoundary>
    );
  }
  const match = matchRoute(ROUTES, path);
  if (match?.route.public) {
    const Screen = match.route.component;
    return (
      <ShellErrorBoundary resetKey={path}>
        <Suspense fallback={<p className="muted lib-msg">{S.app.loading}</p>}>
          <Screen params={match.params} />
        </Suspense>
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
  const [setupTokenNeeded, setSetupTokenNeeded] = useState(false);

  const resetSession = useCallback(async () => {
    remember(false);
    clearPrivateCaches();
    services.sources.resetSession();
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
      setSetupTokenNeeded(v.setup_token_needed ?? false);
      services.sources.setEnabled(v.web_sources ?? false, v.mode, v.hosted_off ?? false);
      if (v.setup_needed) return setAuth("setup");
      const me = await client.call("me");
      services.sources.setAccount(me.owner_id);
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
  }, [client, resetSession, services]);

  useEffect(() => {
    services.unauthorized.handler = () => {
      void resetSession();
    };
    void check();
  }, [check, resetSession, services]);

  // Settings sync (when this browser turned it on) runs while signed in; it
  // loads after the library, outside the first bundle.
  useEffect(() => {
    if (auth !== "in") return;
    let stop: (() => void) | undefined;
    let live = true;
    void import("./settingsSync.ts").then((m) => {
      if (live) stop = m.startSettingsSync(client, services.sources);
    });
    return () => {
      live = false;
      stop?.();
    };
  }, [auth, client, services]);

  useEffect(() => {
    if (auth !== "in") return;
    void sync.start();
    services.sources.start();
    const online = () => {
      sync.reconnect();
      for (const v of services.sources.getState().sources) {
        if (v.status === "offline") void services.sources.scope(v.source.id)?.library.reload();
      }
    };
    const storage = (event: StorageEvent) => {
      if (!event.key || event.key.startsWith("cadenza.source")) services.sources.signedInElsewhere();
    };
    window.addEventListener("storage", storage);
    window.addEventListener("online", online);
    return () => {
      window.removeEventListener("online", online);
      window.removeEventListener("storage", storage);
      sync.stop();
      services.sources.stop();
    };
  }, [auth, sync, services]);

  const signedIn = useCallback(() => {
    remember(true);
    client.call("me").then(
      (me) => services.sources.setAccount(me.owner_id),
      () => undefined,
    );
    if (location.pathname.startsWith("/signin")) history.replaceState(null, "", "/");
    setAuth("in");
  }, [client, services]);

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
        <Lazy>
          {setupByEmail ? (
            <OwnerSetup legal={legal} onDone={signedIn} />
          ) : (
            <Login setup tokenNeeded={setupTokenNeeded} legal={legal} onDone={signedIn} />
          )}
        </Lazy>
      );
    case "app":
      return (
        <Lazy>
          <AppConsent
            go={(u) => location.assign(u)}
            onCancel={() => {
              history.replaceState(null, "", "/");
              setAuth("in");
            }}
          />
        </Lazy>
      );
    case "login":
      return <Lazy>{location.pathname === "/signin/email" ? <EmailLinkPage onDone={signedIn} /> : <SigninPage onDone={signedIn} />}</Lazy>;
    case "error":
      return (
        <AuthPage title="Can't open Cadenza">
          <ErrorText error={error} />
          <Button variant="pri" block className="auth-act" onClick={() => void check()}>
            Try again
          </Button>
        </AuthPage>
      );
    case "in":
      return (
        <SessionProvider value={session}>
          <KeyProvider>
            <Lazy>
              <PasskeyBanner />
            </Lazy>
            <Shell />
          </KeyProvider>
        </SessionProvider>
      );
  }
}
