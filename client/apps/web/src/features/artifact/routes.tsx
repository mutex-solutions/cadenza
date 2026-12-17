import { lazy } from "react";
import type { FeatureRoutes, RouteProps } from "../../app/registry.ts";

// Each screen loads on demand, keeping the first load small (bundle budget).
// The key starts a fresh screen when the address moves to another artifact.
const ArtifactScreen = lazy(() =>
  import("./ArtifactPage.tsx").then(({ default: Page }) => ({
    default: ({ params }: RouteProps) => <Page key={params.id} id={params.id ?? ""} />,
  })),
);
const EditScreen = lazy(() =>
  import("./editor/CanvasEditor.tsx").then(({ default: Editor }) => ({
    default: ({ params }: RouteProps) => <Editor key={`edit-${params.id}`} id={params.id} />,
  })),
);
const NewCanvasScreen = lazy(() =>
  import("./editor/CanvasEditor.tsx").then(({ default: Editor }) => ({
    default: ({ params }: RouteProps) => <Editor key={`new-${params.draft ?? ""}`} draftId={params.draft} />,
  })),
);

/**
 * The artifact feature's screens: `/a/<id>` reads one, `/a/<id>/edit` edits
 * your canvas, `/new` starts one and `/new/<draft>` goes back to its draft.
 * Old thread links (/t/<id>) lead to /a/<id>.
 */
export const artifactRoutes: FeatureRoutes = {
  routes: [
    { name: "artifact", pattern: "/a/:id", frame: "sidebar", component: ArtifactScreen },
    { name: "edit", pattern: "/a/:id/edit", frame: "sidebar", component: EditScreen },
    { name: "new-canvas", pattern: "/new", frame: "sidebar", component: NewCanvasScreen },
    { name: "new-canvas-draft", pattern: "/new/:draft", frame: "sidebar", component: NewCanvasScreen },
  ],
  redirects: [{ from: "/t/:id", to: "/a/:id" }],
};
