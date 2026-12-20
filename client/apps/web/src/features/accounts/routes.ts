import { lazy } from "react";
import type { FeatureRoutes } from "../../app/registry.ts";

/** /admin and its sections; the new-report email's old link (/settings/reports) leads to Content reports. */
export const accountsRoutes: FeatureRoutes = {
  routes: [{ name: "admin", pattern: "/admin/*", frame: "page", component: lazy(() => import("./AdminPage.tsx")) }],
  redirects: [{ from: "/settings/reports", to: "/admin/reports" }],
};
