import { useCallback, useEffect, useMemo, useState } from "react";
import { ApiError } from "@cadenza/core";
import { S } from "@cadenza/strings";
import { ErrorText } from "../components/ErrorText.tsx";
import { EmailLinkPage, handOffToApp, PasskeyBanner, SigninPage } from "../features/signin/index.ts";
import { Login } from "../pages/Login.tsx";
import { KeyProvider } from "./keys.tsx";
import { useServices } from "./services.tsx";
import { SessionProvider } from "./session.tsx";
import { Shell } from "./shell/Shell.tsx";

type Auth = "checking" | "setup" | "login" | "in" | "error";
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
  const services = useServices();
  const { client, sync } = services;
  const [auth, setAuth] = useState<Auth>("checking");
  const [error, setError] = useState<unknown>(null);

  const check = useCallback(async () => {
    setAuth("checking");
    try {
      const v = await client.call("version");
      if (v.setup_needed) return setAuth("setup");
      await client.call("me");
      remember(true);
      // An app opened this sign-in in a browser that is signed in already.
      if (await handOffToApp(client, location.search, (u) => location.assign(u))) return;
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
      setAuth("login");
    };
    void check();
  }, [check, services]);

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
        services.library.stop();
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
          <Login setup onDone={signedIn} />
        </div>
      );
    case "login":
      return location.pathname === "/signin/email" ? <EmailLinkPage onDone={signedIn} /> : <SigninPage onDone={signedIn} />;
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
