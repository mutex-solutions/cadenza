/** The sources UI loads only when web sources are on and one is there or being added (bundle budget). */
import { Suspense, type ComponentProps } from "react";
import { lazy, LoadingBoundary } from "../../app/lazy.ts";
import { welcomePref } from "../../app/prefs.ts";
import { byItself, quietly } from "../../app/staleChunks.ts";
import { useSources } from "./useSources.ts";

const loadBands = () => import("./SourceBands.tsx").then((m) => ({ default: m.SourceBands }));
const loadList = () => import("./SourceList.tsx").then((m) => ({ default: m.SourceList }));
const Bands = lazy(loadBands, byItself());
const List = lazy(loadList, byItself());
const Welcome = lazy(() => import("./WelcomeDialog.tsx"), byItself());
const Add = lazy(() => import("./AddSourceDialog.tsx").then((m) => ({ default: m.AddSourceDialog })));

/** Asks for what shows the other servers before the library does: later it would wait behind everything the library loads. */
export function loadSourceParts(): void {
  for (const load of [loadBands, loadList]) void quietly<unknown>(load).catch(() => undefined);
}

export function LazySourceBands(props: ComponentProps<typeof Bands>) {
  const st = useSources();
  if (!st.enabled || st.sources.length === 0) return <>{props.home(false)}</>;
  return (
    <LoadingBoundary fallback={props.home(false)}>
      <Bands {...props} />
    </LoadingBoundary>
  );
}

export function LazySourceList() {
  const st = useSources();
  if (!st.enabled || st.sources.length === 0) return null;
  return (
    <Suspense fallback={null}>
      <List />
    </Suspense>
  );
}

export function LazyAddSourceDialog() {
  const st = useSources();
  if (!st.enabled || !st.adding) return null;
  return (
    <Suspense fallback={null}>
      <Add />
    </Suspense>
  );
}

/** Welcome to Cadenza: once on a fresh start when this web app can show other servers, or when asked from Settings. */
export function LazyWelcome({ empty }: { empty: boolean }) {
  const st = useSources();
  const w = welcomePref.use();
  if (!st.enabled || st.adding || w === "done" || (w === "new" && (st.sources.length > 0 || !empty))) return null;
  return (
    <Suspense fallback={null}>
      <Welcome />
    </Suspense>
  );
}
