/**
 * The sources UI loads only when this server lets its web app add others and
 * one is there (or being added): a library with one source never downloads
 * it (bundle budget).
 */
import { lazy, Suspense, type ComponentProps } from "react";
import { welcomePref } from "../../app/prefs.ts";
import { useSources } from "./useSources.ts";

const Bands = lazy(() => import("./SourceBands.tsx").then((m) => ({ default: m.SourceBands })));
const List = lazy(() => import("./SourceList.tsx").then((m) => ({ default: m.SourceList })));
const Welcome = lazy(() => import("./WelcomeDialog.tsx"));
const Add = lazy(() => import("./AddSourceDialog.tsx").then((m) => ({ default: m.AddSourceDialog })));

export function LazySourceBands(props: ComponentProps<typeof Bands>) {
  const st = useSources();
  if (!st.enabled || st.sources.length === 0) return <>{props.home}</>;
  return (
    <Suspense fallback={props.home}>
      <Bands {...props} />
    </Suspense>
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

/**
 * Welcome to Cadenza: once, on a fresh start (this server has nothing yet and
 * no other server is added) when this web app can show other servers; or
 * when asked again from Settings.
 */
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
