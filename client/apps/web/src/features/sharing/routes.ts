/** The sharing feature's screen: `/shared` is Shared with you and the share requests. */
import { lazy } from "react";
import type { FeatureRoutes } from "../../app/registry.ts";

/** The path of Shared with you. */
export const SHARED_PATH = "/shared";

export const sharingRoutes: FeatureRoutes = {
  routes: [{ name: "shared", pattern: SHARED_PATH, frame: "sidebar", component: lazy(() => import("./SharedPage.tsx")) }],
};
