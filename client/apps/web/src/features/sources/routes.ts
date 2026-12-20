import { lazy } from "react";
import type { FeatureRoutes } from "../../app/registry.ts";
import { CALLBACK_PATH } from "./registry.ts";

const SourceArtifact = lazy(() => import("./SourceArtifact.tsx"));
const SourceCallback = lazy(() => import("./SourceCallback.tsx"));

/**
 * Other sources' screens: an artifact on one (/sources/<source>/a/<id>), and the
 * page their sign-in comes back to. That page is not public: it shows only once
 * this server's own sign-in and web_sources are known (review of #214).
 */
export const sourcesRoutes: FeatureRoutes = {
  routes: [
    { name: "source-artifact", pattern: "/sources/:source/a/:id", frame: "sidebar", component: SourceArtifact },
    { name: "source-edit", pattern: "/sources/:source/a/:id/edit", frame: "sidebar", component: SourceArtifact },
    { name: "source-draft", pattern: "/sources/:source/new/:draft", frame: "sidebar", component: SourceArtifact },
    { name: "source-callback", pattern: CALLBACK_PATH, frame: "library", component: SourceCallback },
  ],
};
