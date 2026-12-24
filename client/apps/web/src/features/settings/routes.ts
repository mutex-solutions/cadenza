import { lazy } from "../../app/lazy.ts";
import type { FeatureRoutes } from "../../app/registry.ts";

/** Settings is one page; /settings/<section> opens that section (params["*"]). */
export const settingsRoutes: FeatureRoutes = {
  routes: [{ name: "settings", pattern: "/settings/*", frame: "page", component: lazy(() => import("./SettingsPage.tsx")) }],
  // `cadenza login` prints /machines?pair=CODE.
  redirects: [{ from: "/machines", to: "/settings/clients" }],
};
