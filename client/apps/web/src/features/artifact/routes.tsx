import { lazy } from "../../app/lazy.ts";
import type { FeatureRoutes, RouteProps } from "../../app/registry.ts";
import { loadReadingFont } from "../../theme/readingFont.ts";

// Each screen loads on demand, keeping the first load small (bundle budget).
// The key starts a fresh screen when the address moves to another artifact.
const ArtifactScreen = lazy(() => {
  void loadReadingFont();
  return import("./ArtifactPage.tsx").then(({ default: Page }) => ({
    default: ({ params }: RouteProps) => <Page key={params.id} id={params.id ?? ""} />,
  }));
});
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

/** The artifact screens: `/a/<id>`, `/a/<id>/edit`, `/new` and `/new/<draft>`; old `/t/<id>` links redirect. */
export const artifactRoutes: FeatureRoutes = {
  routes: [
    { name: "artifact", pattern: "/a/:id", frame: "sidebar", component: ArtifactScreen },
    { name: "edit", pattern: "/a/:id/edit", frame: "page", component: EditScreen },
    { name: "new-canvas", pattern: "/new", frame: "page", component: NewCanvasScreen },
    { name: "new-canvas-draft", pattern: "/new/:draft", frame: "page", component: NewCanvasScreen },
  ],
  redirects: [{ from: "/t/:id", to: "/a/:id" }],
};
