import { lazy } from "react";
import type { FeatureRoutes } from "../../app/registry.ts";

/** The page a verification email opens; anyone with the token may use it. */
export const signinRoutes: FeatureRoutes = {
  routes: [
    {
      name: "verify-email",
      pattern: "/account/verify-email",
      frame: "library",
      public: true,
      component: lazy(() => import("./VerifyEmailPage.tsx")),
    },
  ],
};
