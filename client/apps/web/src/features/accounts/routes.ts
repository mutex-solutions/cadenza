import { lazy } from "react";
import type { FeatureRoutes } from "../../app/registry.ts";

/** /admin: the server's own settings, for admins (a page of its own, like Settings). */
export const accountsRoutes: FeatureRoutes = {
  routes: [{ name: "admin", pattern: "/admin/*", frame: "page", component: lazy(() => import("./AdminPage.tsx")) }],
};
