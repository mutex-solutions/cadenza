import type { MetadataRoute } from "next";
import { siteUrl } from "@/lib/shared";

export const dynamic = "force-static";

// The site lives at /docs on the web app's domain, so this file is
// /docs/robots.txt. Crawlers read only the domain's /robots.txt: the hosted
// web app's Pages output gets a copy of this file there unless it has its own
// (deploy/hosted/pages/build.sh).
export default function robots(): MetadataRoute.Robots {
  return { rules: { userAgent: "*", allow: "/docs/" }, sitemap: `${siteUrl}/sitemap.xml` };
}
