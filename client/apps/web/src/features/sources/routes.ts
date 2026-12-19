import { lazy } from "react";
import type { FeatureRoutes } from "../../app/registry.ts";
import { CALLBACK_PATH } from "./registry.ts";

const SourceArtifact = lazy(() => import("./SourceArtifact.tsx"));
const SourceCallback = lazy(() => import("./SourceCallback.tsx"));

/**
 * Other sources' screens: an artifact on one (/sources/<source>/a/<id>), and the
 * page their sign-in comes back to, which works before this server's own
 * sign-in is known.
 */
export const sourcesRoutes: FeatureRoutes = {
  routes: [
    { name: "source-artifact", pattern: "/sources/:source/a/:id", frame: "sidebar", component: SourceArtifact },
    { name: "source-edit", pattern: "/sources/:source/a/:id/edit", frame: "sidebar", component: SourceArtifact },
    { name: "source-draft", pattern: "/sources/:source/new/:draft", frame: "sidebar", component: SourceArtifact },
    { name: "source-callback", pattern: CALLBACK_PATH, frame: "library", public: true, component: SourceCallback },
  ],
};
