import { Component, Suspense, useEffect, type ReactNode } from "react";
import { lazy } from "../lazy.ts";
import { tabTitle } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ToastView } from "@cadenza/ui-web";
import { Sidebar } from "../../features/library/Sidebar.tsx";
import { LazyAddSourceDialog as AddSourceDialog } from "../../features/sources/lazy.tsx";
import { needsEverywhere } from "../../features/library/allCounts.ts";
import { useLibrary, useSections } from "../../features/library/useLibrary.ts";
import { useSources } from "../../features/sources/useSources.ts";
import { firstScreenShows, useFirstScreen } from "../firstScreen.ts";
import { useCommandBar, useKeysHelp } from "../help.ts";
import { sidebarPref } from "../prefs.ts";
import { matchRoute, redirectFor } from "../registry.ts";
import { Link, navigate, usePath } from "../router.tsx";
import { REDIRECTS, ROUTES } from "../routes.ts";
import { useServices, useSync } from "../services.tsx";
import { useShellKeys } from "./useShellKeys.ts";

// What catches dropped and picked files comes after the rows, with the + menu that asks it.
const UploadHost = lazy(() => import("../../features/artifact/upload/UploadHost.tsx").then((m) => ({ default: m.UploadHost })));
// The command bar and the `?` list load when someone first opens them, not with the first screen.
const CommandBar = lazy(() => import("./CommandBar.tsx").then((m) => ({ default: m.CommandBar })));
const KeysHelp = lazy(() => import("./KeysHelp.tsx").then((m) => ({ default: m.KeysHelp })));

const EDITORS = new Set(["edit", "new-canvas", "new-canvas-draft", "source-edit", "source-draft"]);

function NotFound({ path }: { path: string }) {
  return (
    <main id="main" className="lib-msg">
      <p role="heading" aria-level={1}>
        {S.app.notFound(path)}
      </p>
      <Link to="/">{S.app.goLibrary}</Link>
    </main>
  );
}

const PAGE_TITLES: Record<string, string> = {
  library: S.library.title,
  settings: S.menu.settings,
  licences: "Open-source licences",
  admin: "Admin",
  shared: "Shared with you",
  "open-link": "Open a link",
  edit: "Edit canvas",
  "new-canvas": "New canvas",
  "new-canvas-draft": "New canvas",
};

/** Shows a reload message instead of a white page when a screen or its lazy chunk fails to load. */
export class ShellErrorBoundary extends Component<{ resetKey: string; children: ReactNode }, { failed: boolean }> {
  override state = { failed: false };

  static getDerivedStateFromError(): { failed: boolean } {
    return { failed: true };
  }

  override componentDidUpdate(prev: Readonly<{ resetKey: string; children: ReactNode }>): void {
    if (this.state.failed && prev.resetKey !== this.props.resetKey) this.setState({ failed: false });
  }

  override render(): ReactNode {
    if (!this.state.failed) return this.props.children;
    return (
      <main id="main" className="lib-msg" role="alert">
        <p>{S.app.loadFailed}</p>
        <button type="button" className="btn" onClick={() => window.location.reload()}>
          {S.app.reload}
        </button>
      </main>
    );
  }
}

/** The signed-in app: the screen for the address in its frame, with the keys, messages and `?` list. */
export function Shell() {
  const path = usePath();
  const { toaster } = useServices();
  const help = useKeysHelp();
  const later = useFirstScreen();
  const commandBar = useCommandBar();
  const sidebar = sidebarPref.use();
  const state = useLibrary();
  const threads = useSync().threads;
  const { rows } = useSections(state);
  const redirect = redirectFor(REDIRECTS, path);
  const match = redirect ? null : matchRoute(ROUTES, path);
  const reading = match?.route.frame === "sidebar";
  const page = match?.route.frame === "page";
  const onSource = match?.route.name === "source-artifact";
  const currentId = match?.route.name === "artifact" || onSource ? match?.params.id : undefined;
  const currentSource = onSource ? match?.params.source : undefined;

  useEffect(() => {
    if (redirect) navigate(redirect + location.search, { replace: true });
  }, [redirect]);

  // The library says itself when its rows show; every other screen has what it needs with it.
  const inLibrary = match?.route.name === "library";
  useEffect(() => {
    if (!inLibrary) firstScreenShows();
  }, [inLibrary]);

  const need = needsEverywhere(state.counts?.needs_you ?? 0, useSources());
  const currentTitle =
    currentId && !onSource
      ? ([...state.items, ...state.starred].find((it) => it.id === currentId)?.title ?? threads[currentId]?.thread.title)
      : undefined;
  const pageTitle = match
    ? match.route.name === "artifact"
      ? (currentTitle ?? "Artifact")
      : (PAGE_TITLES[match.route.name] ?? match.route.name)
    : redirect
      ? S.library.title
      : "Not found";
  useEffect(() => {
    document.title = tabTitle(need, pageTitle);
  }, [need, pageTitle]);
  // Signed out, the tab no longer names what was open.
  useEffect(() => () => void (document.title = S.app.name), []);

  useShellKeys({ reading, editing: EDITORS.has(match?.route.name ?? ""), rows, currentId: onSource ? undefined : currentId });

  let body;
  if (redirect) body = null;
  else if (!match) body = <NotFound path={path} />;
  else {
    const Screen = match.route.component;
    const screen = (
      <Suspense fallback={<p className="muted lib-msg">{S.app.loading}</p>}>
        <Screen params={match.params} />
      </Suspense>
    );
    body = page ? (
      <main id="main" className="page-main">
        {screen}
      </main>
    ) : reading ? (
      <div className={`reading${sidebar ? " with-side" : ""}`}>
        {sidebar && <Sidebar currentId={currentId} currentSource={currentSource} />}
        <main id="main" className="reading-main">
          {screen}
        </main>
      </div>
    ) : (
      screen
    );
  }

  return (
    <>
      <a className="skip" href="#main">
        {S.app.skip}
      </a>
      <ShellErrorBoundary resetKey={path}>{body}</ShellErrorBoundary>
      <Suspense fallback={null}>{later && <UploadHost />}</Suspense>
      <AddSourceDialog />
      <ToastView toaster={toaster} />
      <Suspense fallback={null}>
        {help && <KeysHelp />}
        {commandBar && <CommandBar />}
      </Suspense>
    </>
  );
}
