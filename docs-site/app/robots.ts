import type { MetadataRoute } from "next";
import { basePath, siteUrl } from "@/lib/shared";

export const dynamic = "force-static";

// The site lives at /cadenza/docs on the company site, so this file is
// /cadenza/docs/robots.txt. Crawlers read only the domain's /robots.txt: the
// company site lists this sitemap there.
export default function robots(): MetadataRoute.Robots {
  return { rules: { userAgent: "*", allow: `${basePath}/` }, sitemap: `${siteUrl}/sitemap.xml` };
}
