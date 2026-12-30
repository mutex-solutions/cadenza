import { Suspense, useCallback, useEffect, useMemo, useRef, useState, type ReactElement, type ReactNode } from "react";
import { lazy, LoadingBoundary } from "./lazy.ts";
import { afterFirstScreen, useFirstScreen, withFirstScreen } from "./firstScreen.ts";
import { restWhenHidden } from "./restWhenHidden.ts";
import { whenOnline } from "./whenOnline.ts";
import { readVersion } from "@cadenza/app-state";
import { appRequest } from "@cadenza/app-state/web";
import { ApiError, type Client, type Output } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { AuthPage, Button, ErrorText } from "@cadenza/ui-web";
import { flushSync } from "react-dom";

// The signed-out screens load on use: a signed-in visit never downloads them (bundle budget).
const signin = () => import("../features/signin/index.ts");
const AppConsent = lazy(() => signin().then((m) => ({ default: m.AppConsent })));
const EmailLinkPage = lazy(() => signin().then((m) => ({ default: m.EmailLinkPage })));
const Login = lazy(() => signin().then((m) => ({ default: m.Login })));
const OwnerSetup = lazy(() => signin().then((m) => ({ default: m.OwnerSetup })));
const SigninPage = lazy(() => signin().then((m) => ({ default: m.SigninPage })));
// On its own: the pages above come with much that nobody signed in needs.
const OtherAccount = lazy(() => signin().then((m) => ({ default: m.OtherAccount })));
const SigninFailed = lazy(() => signin().then((m) => ({ default: m.SigninFailed })));
const PasskeyBanner = lazy(() => import("../features/signin/PasskeyBanner.tsx").then((m) => ({ default: m.PasskeyBanner })), byItself());
// Files dropped before it is here are kept by start.js.
const NoFiles = lazy(() => import("../features/artifact/upload/NoFiles.tsx").then((m) => ({ default: m.NoFiles })), byItself());
const VerifyEmailPage = lazy(() => signin().then((m) => ({ default: m.VerifyEmailPage })));

/** Waits quietly for a lazy screen: the page background, no flash of text. */
function Lazy({ children }: { children: ReactNode }) {
  return <Suspense fallback={null}>{children}</Suspense>;
}
import { countLostDrops } from "../features/artifact/upload/earlyFiles.ts";
import { enterAccount } from "./account.ts";
import { ACCOUNT_KEY, OWED_KEY, read, SESSION_KEY, SIGNED_IN, write } from "./kept.ts";
import { groupByPref } from "./prefs.ts";
import { KeyProvider } from "./keys.tsx";
import { forgetWords } from "./unsentWords.ts";
import { useUnsavedCanvases } from "./useUnsavedCanvases.ts";
import { matchRoute } from "./registry.ts";
import { usePath } from "./router.tsx";
import { ROUTES } from "./routes.ts";
import { endSearches, hideOldSearches } from "./searchAddress.ts";
import { byItself, quietly, withLaterCalls } from "./staleChunks.ts";
import { sendingFiles, useServices, type Services } from "./services.tsx";
import { SessionProvider } from "./session.tsx";
import { cookieValue, noteSession, oweSignOut, useOwedSignOut } from "./useOwedSignOut.ts";
import { Shell, ShellErrorBoundary } from "./shell/Shell.tsx";
import { loadSourceParts } from "../features/sources/lazy.tsx";

// Loaded once someone is signed in, so it is at hand when they sign out offline.
const signedOut = () => import("./signedOut.ts");

/** The longest the library waits for the screen a new account may see first: nobody is held up at sign-up. */
const NAME_WAIT_MS = 4000;

type Auth = "checking" | "setup" | "login" | "app" | "other" | "failed" | "name" | "in" | "error";

/** The screen for their @name when the server asks for it. Whatever goes wrong, or takes too long, leads to the library. */
const nameScreenFor = (client: Client, role: string | undefined, onDone: () => void) =>
  Promise.race([
    withLaterCalls(() => import("../features/names/afterSignUp.tsx")).then((m) => m.afterSignUp(client, role, onDone)),
    new Promise<undefined>((r) => setTimeout(r, NAME_WAIT_MS)),
  ]).catch(() => undefined);

export function App() {
  const path = usePath();
  const match = matchRoute(ROUTES, path);
  useEffect(countLostDrops, []);
  if (path === "/account/verify-email") {
    return (
      <>
        <NoFiles />
        <ShellErrorBoundary resetKey={path}>
          <Lazy>
            <VerifyEmailPage />
          </Lazy>
        </ShellErrorBoundary>
      </>
    );
  }
  if (match?.route.public) {
    const Screen = match.route.component;
    return (
      <>
        <NoFiles />
        <ShellErrorBoundary resetKey={path}>
          <LoadingBoundary fallback={<p className="muted lib-msg">{S.app.loading}</p>}>
            <Screen params={match.params} />
          </LoadingBoundary>
        </ShellErrorBoundary>
      </>
    );
  }
  return <SignedIn />;
}

/**
 * A screen before the app takes no files. One dropped before it showed waits for the library, unless this sign-in is
 * for an app or leads to another address: then it can't come along.
 */
function BeforeApp({ children }: { children: ReactNode }) {
  return (
    <>
      <NoFiles keep={!appRequest(location.search) && !new URLSearchParams(location.search).has("return")} />
      <Lazy>{children}</Lazy>
    </>
  );
}

/** Who is signed in now, asked again when the answer is about before they signed in, e.g. in another tab. */
const whoIsIn = (client: Client): Promise<Output<"me">> =>
  client.call("me").catch((e: unknown) => {
    if (e instanceof ApiError && e.earlier) return whoIsIn(client);
    throw e;
  });

/**
 * Learns who is signed in; what the browser keeps of anyone else is gone when it resolves. Gives their role when they
 * signed in just now, not when they, rather than somebody else, were signed in here before. A page that only opened
 * keeps the mark of its sign-in; a new sign-in gets its own.
 */
async function enterAs(services: Services, setMe: (me: Output<"me">) => void, opened?: boolean): Promise<{ role?: string } | undefined> {
  const before = read(SIGNED_IN);
  const account = read(ACCOUNT_KEY);
  const me = await whoIsIn(services.client);
  await enterAccount(services, me.owner_id);
  setMe(me);
  noteSession(me);
  write(SIGNED_IN, (opened && read(SIGNED_IN)) || `${Math.random()}`);
  return before && (!account || account === me.owner_id) ? undefined : { role: me.role };
}

/** Sign-in, or what an emailed link opened: for as long as it shows, as the link takes itself out of the address. */
function AtSignIn({ dropped, ...page }: { onDone: () => void; back: number; dropped: boolean }) {
  const [link] = useState(() => location.pathname === "/signin/email");
  return link && !dropped ? <EmailLinkPage onDone={page.onDone} /> : <SigninPage {...page} dropped={dropped} />;
}

/** The server describes itself at startup or, when it was away then, on reconnect. */
function useServer() {
  const { client, sources } = useServices();
  const [version, setVersion] = useState<Output<"version">>();
  const hear = useCallback(
    async (current: () => boolean = () => true) => {
      const v = await readVersion(client);
      if (!current()) return v;
      setVersion(v);
      await sources.ready();
      if (current()) sources.setEnabled(v.web_sources ?? false, v.mode, v.hosted_off ?? false);
      return v;
    },
    [client, sources],
  );
  return { hear, version };
}

function useReconnect(
  enabled: boolean,
  turn: { current: number },
  hear: ReturnType<typeof useServer>["hear"],
  check: () => Promise<void>,
  setUnheard: (value: boolean) => void,
  setMe: (me: Output<"me">) => void,
) {
  const services = useServices();
  // The server is back: the app learns behind the screens what it could not ask as it opened.
  useEffect(() => {
    if (!enabled) return;
    const mine = turn.current;
    let live = true;
    let checking = false;
    const stop = services.onChange(async () => {
      const mark = read(SIGNED_IN);
      if (!mark || checking) return;
      const current = () => live && mine === turn.current && mark === read(SIGNED_IN);
      checking = true;
      try {
        await hear(current);
        if (!current()) return;
        const me = await services.client.call("me");
        if (!current()) return;
        // Reconnecting checks the existing sign-in. Only a full check may start another one.
        if (me.owner_id !== read(ACCOUNT_KEY)) return void check();
        services.sources.setAccount(me.owner_id);
        setMe(me);
        noteSession(me);
        setUnheard(false);
      } catch {
        // The next change tries again.
      } finally {
        checking = false;
      }
    });
    return () => {
      live = false;
      stop();
    };
  }, [check, enabled, hear, services, setMe, setUnheard, turn]);
}

function useLiveSources(signedIn: boolean, services: Services) {
  const { sync } = services;
  useEffect(() => {
    if (!signedIn) return;
    const group = () => services.library.setGroupBy(groupByPref.get());
    group();
    const stopGrouping = groupByPref.subscribe(group);
    // Give the rows the connection first. The sign-in check fixed where the stream replays from.
    let active = true;
    withFirstScreen(() => {
      if (active) void sync.start();
    });
    const stopResting = restWhenHidden(sync);
    // Without another server in the list nothing shows of them: what talks to them can come later.
    const { sources } = services;
    const unstarted = sources.listed() ? void sources.start() : afterFirstScreen(() => sources.start());
    const stopAsking = whenOnline(() => {
      sync.reconnect();
      services.sources.retrySignOuts();
      services.sources.askNow();
    });
    const storage = (event: StorageEvent) => {
      if (!event.key || event.key.startsWith("cadenza.source")) services.sources.signedInElsewhere();
    };
    window.addEventListener("storage", storage);
    return () => {
      stopAsking();
      window.removeEventListener("storage", storage);
      active = false;
      stopGrouping();
      stopResting();
      unstarted?.();
      sync.stop();
      services.sources.stop();
    };
  }, [signedIn, sync, services]);
}

/** Everything behind sign-in: first run, log in, then the app. */
function SignedIn() {
  const services = useServices();
  const { client, sync } = services;
  const [auth, setAuth] = useState<Auth>("checking");
  const [me, setMe] = useState<Output<"me">>();
  const role = me?.role;
  const [error, setError] = useState<unknown>(null);
  const { hear, version } = useServer();
  /** The app opened while the server was away: what it says of itself is still to be heard. */
  const [unheard, setUnheard] = useState(false);
  const [nameScreen, setNameScreen] = useState<ReactElement>();

  /** Counts sign-ins and sign-outs: what one was still waiting for is not shown after the next. */
  const turn = useRef(0);
  const later = useFirstScreen();

  const resetSession = useCallback(async () => {
    const mine = ++turn.current;
    write(SIGNED_IN, null);
    write(SESSION_KEY, null);
    setMe(undefined);
    setUnheard(false);
    endSearches();
    signedOut().then(
      (m) => m.dropTraces(),
      () => undefined,
    );
    // The page goes first: a part of it that shows only now would load the library again after it was emptied. Someone
    // who is at sign-in already stays there.
    flushSync(() => setAuth((now) => (now === "in" ? "checking" : now)));
    services.sources.resetSession();
    services.library.stop();
    await sync.clear();
    // Emptying can take long enough for somebody to sign in.
    if (mine === turn.current) setAuth("login");
  }, [services, sync]);

  const enter = useCallback((opened?: boolean) => enterAs(services, setMe, opened), [services]);

  const open = useCallback(
    async (now?: { role?: string }) => {
      const mine = ++turn.current;
      if (location.pathname.startsWith("/signin")) {
        // Somebody signed in already, here or in another tab, came to the sign-in page on the way to another one.
        const back = location.search && (await signin()).safeReturn(location.search);
        if (back) return location.replace(back);
        history.replaceState(null, "", "/");
      }
      const screen = now && (await nameScreenFor(client, now.role, () => setAuth("in")));
      if (mine !== turn.current) return;
      setNameScreen(screen);
      setAuth(screen ? "name" : "in");
    },
    [client],
  );

  const failed = useCallback(
    async (e: unknown) => {
      if (e instanceof ApiError && e.unauthorized) return await resetSession();
      if (e instanceof ApiError && e.offline && read(SIGNED_IN)) {
        setMe(undefined);
        setUnheard(true);
        return setAuth("in"); // offline: show the saved copy
      }
      setError(e);
      setAuth("error");
    },
    [resetSession],
  );

  const check = useCallback(async () => {
    setAuth("checking");
    setUnheard(false);
    if (services.sources.listed()) loadSourceParts();
    try {
      const v = await hear();
      if (v.setup_needed) return setAuth("setup");
      if (read(OWED_KEY) && !(await (await signedOut()).endOwedSession(client, cookieValue()))) return await resetSession();
      // An emailed link signs its own person in, whoever is signed in here; opening the app would drop it.
      if (location.pathname === "/signin/email" && location.hash.includes("token=")) return setAuth("login");
      const now = await enter(true);
      // An app opened this sign-in in a browser that is signed in already:
      // ask first, since any link can carry an app's challenge.
      if (location.pathname.startsWith("/signin") && appRequest(location.search)) return setAuth("app");
      if (location.pathname === "/signin" && new URLSearchParams(location.search).has("other")) return setAuth("other");
      // Only as the page opens: whoever signed in since has left the failed one behind.
      if (!turn.current && location.pathname === "/signin" && new URLSearchParams(location.search).has("error")) return setAuth("failed");
      await open(now);
    } catch (e) {
      await failed(e);
    }
  }, [client, enter, failed, hear, open, resetSession, services]);

  useEffect(() => {
    services.unauthorized.handler = () => {
      void resetSession();
    };
    void check();
  }, [check, resetSession, services]);

  useReconnect(auth === "in" && unheard, turn, hear, check, setUnheard, setMe);

  useEffect(() => {
    const elsewhere = (e: StorageEvent) =>
      void signedOut().then((m) => m.changedElsewhere(e, sync, resetSession, auth === "login" ? check : undefined));
    window.addEventListener("storage", elsewhere);
    return () => window.removeEventListener("storage", elsewhere);
  }, [auth, check, resetSession, sync]);

  const back = useOwedSignOut(client, auth, check);

  useEffect(() => (auth === "login" ? hideOldSearches() : undefined), [auth]);

  useEffect(() => {
    if (auth !== "in" || !later) return;
    quietly(signedOut).catch(() => undefined);
    quietly(sendingFiles).catch(() => undefined);
  }, [auth, later]);

  // With the rows, not after them: what has focus may go away as soon as they show.
  useEffect(() => {
    if (auth !== "in") return;
    const kept = quietly(() => import("./keepFocus.ts")).then(
      (m) => m.keepFocus(),
      () => undefined,
    );
    return () => void kept.then((stop) => stop?.());
  }, [auth]);

  // Settings sync, and sending canvas text a closed tab left here, load after the library, outside the first bundle.
  useEffect(() => {
    if (auth !== "in" || !later) return;
    let stop: (() => void) | undefined;
    let live = true;
    void quietly(() => import("./background.ts")).then((m) => {
      if (live) stop = m.startBackground(client, services);
    });
    return () => {
      live = false;
      stop?.();
    };
  }, [auth, client, services, later]);

  useUnsavedCanvases(auth === "in", services);

  useLiveSources(auth === "in", services);

  /** The server signed somebody in, and then knew nobody: the browser kept no cookie. */
  const [dropped, setDropped] = useState(false);
  const signedIn = useCallback(() => {
    setDropped(false);
    void enter()
      .then(open)
      .catch((e: unknown) => {
        setDropped(e instanceof ApiError && e.unauthorized);
        return failed(e);
      });
  }, [enter, failed, open]);

  const session = useMemo(() => {
    const logout = async () => {
      // First: an editor or a send that fails on the way out would keep its words again.
      forgetWords();
      oweSignOut();
      // Without the module (out of reach before it loaded) the server is still asked.
      await signedOut()
        .then(
          (m) => m.signOut(client),
          () => client.call("logout"),
        )
        .catch(() => undefined);
      await resetSession();
    };
    return {
      role,
      logout,
      accountDeleted: async () => {
        await logout();
        // When it can't load what forgets, the account stays named and goes when the next person signs in.
        await import("./forgetAccount.ts").then((m) => m.forgetDeletedAccount(services)).catch(() => undefined);
      },
    };
  }, [client, resetSession, role, services]);

  switch (auth) {
    case "setup":
      return (
        <BeforeApp>
          {version?.setup_by_email ? (
            <OwnerSetup legal={version?.legal} onDone={signedIn} />
          ) : (
            <Login
              setup
              tokenNeeded={version?.setup_token_needed ?? false}
              local={version?.mode === "local"}
              legal={version?.legal}
              onDone={signedIn}
            />
          )}
        </BeforeApp>
      );
    case "app":
    case "other":
    case "failed": {
      const stay = () => {
        history.replaceState(null, "", "/");
        setAuth("in");
      };
      return (
        <BeforeApp>
          {auth === "app" ? (
            <AppConsent go={(u) => location.assign(u)} onCancel={stay} />
          ) : auth === "other" ? (
            <OtherAccount onSignOut={session.logout} onStay={stay} />
          ) : (
            <SigninFailed onStay={stay} />
          )}
        </BeforeApp>
      );
    }
    case "name":
      return <BeforeApp>{nameScreen}</BeforeApp>;
    case "login":
      return (
        <BeforeApp>
          <AtSignIn onDone={signedIn} back={back} dropped={dropped} />
        </BeforeApp>
      );
    case "error":
      return (
        <BeforeApp>
          <AuthPage title="Can't open Cadenza">
            <ErrorText error={error} />
            <Button variant="pri" block className="auth-act" onClick={() => void check()}>
              Try again
            </Button>
          </AuthPage>
        </BeforeApp>
      );
    // Together: a key pressed while the app says Loading… is for the screen that comes. Any other screen drops it.
    case "checking":
    case "in":
      return (
        <SessionProvider value={session}>
          <KeyProvider ready={auth === "in"}>
            {auth === "checking" ? (
              <p className="muted lib-msg">{S.app.loading}</p>
            ) : (
              <>
                <Lazy>{later && me && <PasskeyBanner initial={me} />}</Lazy>
                <Shell />
              </>
            )}
          </KeyProvider>
        </SessionProvider>
      );
  }
}
