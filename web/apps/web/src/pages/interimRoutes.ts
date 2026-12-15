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

/**
 * The v0.1 settings and machines screens inside the new shell, until
 * src/features/settings exports its own settingsRoutes.
 */
export const interimSettingsRoutes: FeatureRoutes = {
  routes: [{ name: "settings", pattern: "/settings/*", frame: "sidebar", component: lazy(() => import("./SettingsInterim.tsx")) }],
  // `cadenza login` prints /machines?pair=CODE.
  redirects: [{ from: "/machines", to: "/settings/machines" }],
};
