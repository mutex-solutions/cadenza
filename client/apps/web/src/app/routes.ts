import { templateRoutes } from "../features/templates/routes.ts";
import { accountsRoutes } from "../features/accounts/routes.ts";
import { artifactRoutes } from "../features/artifact/routes.tsx";
import { hostedRoutes } from "../features/hosted/routes.ts";
import { libraryRoutes } from "../features/library/routes.ts";
import { linksRoutes } from "../features/links/routes.tsx";
import { settingsRoutes } from "../features/settings/routes.ts";
import { sharingRoutes } from "../features/sharing/routes.ts";
import { sourcesRoutes } from "../features/sources/routes.ts";
import { combine } from "./registry.ts";

/**
 * Every screen and its address, one FeatureRoutes per feature. Only the
 * library loads with the app; every other screen is a React.lazy chunk (bundle budget).
 */
export const { routes: ROUTES, redirects: REDIRECTS } = combine([
  libraryRoutes,
  templateRoutes,
  artifactRoutes,
  settingsRoutes,
  hostedRoutes,
  linksRoutes,
  sharingRoutes,
  accountsRoutes,
  sourcesRoutes,
]);
