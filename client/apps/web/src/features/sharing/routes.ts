/** The sharing screens: `/shared` (Shared with you) and `/connect` (confirm a server by code). */
import { lazy } from "../../app/lazy.ts";
import type { FeatureRoutes } from "../../app/registry.ts";
import { SHARED_PATH } from "./path.ts";

export const sharingRoutes: FeatureRoutes = {
  routes: [
    { name: "shared", pattern: SHARED_PATH, frame: "sidebar", component: lazy(() => import("./SharedPage.tsx")) },
    { name: "connect", pattern: "/connect", frame: "page", component: lazy(() => import("./ConnectPage.tsx")) },
  ],
};
