/** The sources UI loads only when web sources are on and one is there or being added (bundle budget). */
import { Suspense, type ComponentProps } from "react";
import { lazy } from "../../app/lazy.ts";
import { welcomePref } from "../../app/prefs.ts";
import { useSources } from "./useSources.ts";

const Bands = lazy(() => import("./SourceBands.tsx").then((m) => ({ default: m.SourceBands })));
const List = lazy(() => import("./SourceList.tsx").then((m) => ({ default: m.SourceList })));
const Welcome = lazy(() => import("./WelcomeDialog.tsx"));
const Add = lazy(() => import("./AddSourceDialog.tsx").then((m) => ({ default: m.AddSourceDialog })));

export function LazySourceBands(props: ComponentProps<typeof Bands>) {
  const st = useSources();
  if (!st.enabled || st.sources.length === 0) return <>{props.home(false)}</>;
  return (
    <Suspense fallback={props.home(false)}>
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
