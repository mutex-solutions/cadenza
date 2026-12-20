/** The sharing feature's screens: `/shared` is Shared with you and the share requests; `/connect` confirms a server by code. */
import { lazy } from "react";
import type { FeatureRoutes } from "../../app/registry.ts";

/** The path of Shared with you. */
export const SHARED_PATH = "/shared";

export const sharingRoutes: FeatureRoutes = {
  routes: [
    { name: "shared", pattern: SHARED_PATH, frame: "sidebar", component: lazy(() => import("./SharedPage.tsx")) },
    // Another server asks to publish here; its owner confirms the code.
    { name: "connect", pattern: "/connect", frame: "page", component: lazy(() => import("./ConnectPage.tsx")) },
  ],
};
