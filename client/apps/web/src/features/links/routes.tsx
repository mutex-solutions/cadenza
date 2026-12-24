import { lazy } from "../../app/lazy.ts";
import { useSearch } from "../../app/router.tsx";
import type { FeatureRoutes } from "../../app/registry.ts";

const OpenLinkScreen = lazy(() =>
  import("./OpenLink.tsx").then(({ default: Page }) => ({
    default: function OpenLinkRoute() {
      const search = useSearch();
      return <Page initial={new URLSearchParams(search).get("url") ?? ""} />;
    },
  })),
);

/** The links feature's screen: `/open?url=<link>`, for links that arrive from outside; + → Open a link is a dialog. */
export const linksRoutes: FeatureRoutes = {
  routes: [{ name: "open-link", pattern: "/open", frame: "sidebar", component: OpenLinkScreen }],
};
