import { lazy } from "../../app/lazy.ts";
import type { FeatureRoutes } from "../../app/registry.ts";

/**
 * /admin and its sections, and the sign-in page's preview its Sign-in section opens (public: it shows nothing private);
 * the new-report email's old link (/settings/reports) leads to Content reports.
 */
export const accountsRoutes: FeatureRoutes = {
  routes: [
    { name: "admin", pattern: "/admin/*", frame: "page", component: lazy(() => import("./AdminPage.tsx")) },
    {
      name: "signin-preview",
      pattern: "/signin/preview",
      frame: "page",
      public: true,
      component: lazy(() => import("../signin/index.ts").then((m) => ({ default: m.SigninPreview }))),
    },
  ],
  redirects: [{ from: "/settings/reports", to: "/admin/reports" }],
};
