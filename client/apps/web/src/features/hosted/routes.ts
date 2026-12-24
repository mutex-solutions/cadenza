import { lazy } from "../../app/lazy.ts";
import type { FeatureRoutes } from "../../app/registry.ts";

/** The hosted service's public forms: report content, and counter a takedown. No sign-in. */
export const hostedRoutes: FeatureRoutes = {
  routes: [
    { name: "report", pattern: "/report", frame: "library", public: true, component: lazy(() => import("./ReportPage.tsx")) },
    {
      name: "report-counter",
      pattern: "/report/counter",
      frame: "library",
      public: true,
      component: lazy(() => import("./CounterPage.tsx")),
    },
  ],
};
