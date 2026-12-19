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
 * Every screen and its address (ADR-0007: real paths, Back and reload work).
 * Each feature brings its own FeatureRoutes from `features/<name>/routes.ts`;
 * plugging one in is one line here. Only the library loads with the app;
 * every other screen is a React.lazy chunk (bundle budget, guidelines §9).
 */
export const { routes: ROUTES, redirects: REDIRECTS } = combine([
  libraryRoutes,
  artifactRoutes,
  settingsRoutes,
  hostedRoutes,
  linksRoutes,
  sharingRoutes,
  accountsRoutes,
  sourcesRoutes,
]);
