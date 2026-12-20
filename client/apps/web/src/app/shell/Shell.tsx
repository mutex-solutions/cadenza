import { Component, Suspense, useEffect, type ReactNode } from "react";
import { tabTitle } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ToastView } from "@cadenza/ui-web";
import { UploadHost } from "../../features/artifact/upload/UploadHost.tsx";
import { Sidebar } from "../../features/library/Sidebar.tsx";
import { LazyAddSourceDialog as AddSourceDialog } from "../../features/sources/lazy.tsx";
import { useLibrary, useSections } from "../../features/library/useLibrary.ts";
import { useKeysHelp } from "../help.ts";
import { sidebarPref } from "../prefs.ts";
import { matchRoute, redirectFor } from "../registry.ts";
import { Link, navigate, usePath } from "../router.tsx";
import { REDIRECTS, ROUTES } from "../routes.ts";
import { useServices, useSync } from "../services.tsx";
import { KeysHelp } from "./KeysHelp.tsx";
import { useShellKeys } from "./useShellKeys.ts";

function NotFound({ path }: { path: string }) {
  return (
    <main id="main" className="lib-msg">
      <p>{S.app.notFound(path)}</p>
      <Link to="/">{S.app.goLibrary}</Link>
    </main>
  );
}

const PAGE_TITLES: Record<string, string> = {
  library: S.library.title,
  settings: S.menu.settings,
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

/**
 * The signed-in app: picks the screen for the address from the route
 * registry and puts it in its frame (the full-page library, or beside the
 * one sidebar), with the keys, messages and `?` list every screen shares.
 */
export function Shell() {
  const path = usePath();
  const { toaster } = useServices();
  const help = useKeysHelp();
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

  const need = state.counts?.needs_you ?? 0;
  const currentTitle =
    currentId && !onSource ? (state.items.find((it) => it.id === currentId)?.title ?? threads[currentId]?.thread.title) : undefined;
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

  useShellKeys(reading, rows, onSource ? undefined : currentId);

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
      <UploadHost />
      <AddSourceDialog />
      <ToastView toaster={toaster} />
      {help && <KeysHelp />}
    </>
  );
}
