import { lazy, type ReactNode } from "react";
import { matchArtifact } from "./paths.ts";

// Both screens load on demand, keeping the first load small (bundle budget).
const ArtifactPage = lazy(() => import("./ArtifactPage.tsx"));
const CanvasEditor = lazy(() => import("./editor/CanvasEditor.tsx"));

/**
 * The artifact feature's screens for the app's routes: `/a/<id>` reads one,
 * `/a/<id>/edit` edits your canvas, `/new` starts one. Null for other paths.
 * The shell renders it inside its Suspense.
 */
export function artifactScreen(path: string): ReactNode | null {
  const r = matchArtifact(path);
  switch (r?.name) {
    case "artifact":
      return <ArtifactPage key={r.id} id={r.id} />;
    case "edit":
      return <CanvasEditor key={`edit-${r.id}`} id={r.id} />;
    case "new-canvas":
      return <CanvasEditor key="new" />;
    default:
      return null;
  }
}
