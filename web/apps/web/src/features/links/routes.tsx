import { lazy } from "react";
import { useSearch } from "../../app/router.tsx";
import type { FeatureRoutes } from "../../app/registry.ts";

/** The path of the Open a link screen; ?url= fills in the link. */
export const OPEN_LINK_PATH = "/open";

const OpenLinkScreen = lazy(() =>
  import("./OpenLink.tsx").then(({ default: Page }) => ({
    default: function OpenLinkRoute() {
      const search = useSearch();
      return <Page initial={new URLSearchParams(search).get("url") ?? ""} />;
    },
  })),
);

/** The links feature's screen: `/open` asks the server what a pasted link points at (R46). */
export const linksRoutes: FeatureRoutes = {
  routes: [{ name: "open-link", pattern: OPEN_LINK_PATH, frame: "sidebar", component: OpenLinkScreen }],
};
