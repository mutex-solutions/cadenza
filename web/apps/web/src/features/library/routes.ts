import type { FeatureRoutes } from "../../app/registry.ts";
import LibraryPage from "./LibraryPage.tsx";

/** The library is the landing page; it loads with the app (not lazy). */
export const libraryRoutes: FeatureRoutes = {
  routes: [{ name: "library", pattern: "/", frame: "library", component: LibraryPage }],
  // v0.1 had a separate archived page; the library's filter line covers it now.
  redirects: [{ from: "/archived", to: "/" }],
};
