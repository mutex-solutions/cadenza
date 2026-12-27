// The catalog loads only when it is opened.
import { lazy } from "../../app/lazy.ts";
import type { FeatureRoutes } from "../../app/registry.ts";
export const templateRoutes: FeatureRoutes = {
  routes: [{ name: "templates", pattern: "/templates/*", frame: "sidebar", component: lazy(() => import("./Templates.tsx")) }],
};
