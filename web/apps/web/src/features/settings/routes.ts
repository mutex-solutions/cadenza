import { lazy } from "react";
import type { FeatureRoutes } from "../../app/registry.ts";

/** Settings is one page; /settings/<section> scrolls to that section (params["*"]). */
export const settingsRoutes: FeatureRoutes = {
  routes: [{ name: "settings", pattern: "/settings/*", frame: "sidebar", component: lazy(() => import("./SettingsPage.tsx")) }],
  // `cadenza login` prints /machines?pair=CODE.
  redirects: [{ from: "/machines", to: "/settings/machines" }],
};
