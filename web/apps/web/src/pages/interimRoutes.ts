import { lazy } from "react";
import type { FeatureRoutes } from "../app/registry.ts";

/**
 * The v0.1 artifact screen inside the new shell, until src/features/artifact
 * exports its own artifactRoutes.
 */
export const interimArtifactRoutes: FeatureRoutes = {
  routes: [{ name: "artifact", pattern: "/a/:id", frame: "sidebar", component: lazy(() => import("./ArtifactInterim.tsx")) }],
  // Thread links from agents and notifications (v0.1).
  redirects: [{ from: "/t/:id", to: "/a/:id" }],
};
